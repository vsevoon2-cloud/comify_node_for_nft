package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	metadatav1 "ainft.local/contracts/gen/metadata/v1"
	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"golang.org/x/crypto/sha3"
)

type ingestRequestJSON struct {
	TaskID     string                 `json:"task_id"`
	AssetID    string                 `json:"asset_id"`
	Kind       string                 `json:"kind"` // image|final_latent|step_latent|provenance
	Provenance map[string]any         `json:"provenance"`
	FilePath   string                 `json:"file_path"`   // relative to COMFYUI_SHARED_DIR
	StepNumber int                    `json:"step_number"` // for step_latent
	Extra      map[string]interface{} `json:"-"`
}

type ingestResponse struct {
	AssetID        string `json:"asset_id"`
	TaskID         string `json:"task_id"`
	Status         string `json:"status"` // OK | DUPLICATE
	ContentURI     string `json:"content_uri,omitempty"`
	ProvenanceHash string `json:"provenance_hash,omitempty"`
	Error          string `json:"error,omitempty"`
}

func (r *Router) HTTPHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/ingest/comfyui", r.handleComfyUIIngest)
	mux.HandleFunc("/v1/comfyui/health", r.handleComfyUIHealth)
	mux.HandleFunc("/v1/reveal/plan", r.handleRevealPlan)
	return mux
}

func (r *Router) handleComfyUIHealth(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(req.Context(), 3*time.Second)
	defer cancel()
	if err := r.checkComfyUI(ctx); err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}

func (r *Router) checkComfyUI(ctx context.Context) error {
	base := strings.TrimRight(os.Getenv("COMFYUI_BASE_URL"), "/")
	if base == "" {
		base = "http://comfyui:8188"
	}
	u := base + "/system_stats"
	hreq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	cl := &http.Client{Timeout: 3 * time.Second}
	resp, err := cl.Do(hreq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		slurp, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("comfyui health http %d: %s", resp.StatusCode, strings.TrimSpace(string(slurp)))
	}
	return nil
}

func (r *Router) handleComfyUIIngest(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ct, _, _ := mime.ParseMediaType(req.Header.Get("Content-Type"))
	switch strings.ToLower(ct) {
	case "application/json", "":
		r.handleComfyUIIngestJSON(w, req)
		return
	default:
		if strings.HasPrefix(strings.ToLower(ct), "multipart/") {
			r.handleComfyUIIngestMultipart(w, req)
			return
		}
		http.Error(w, "unsupported content-type", http.StatusUnsupportedMediaType)
		return
	}
}

func (r *Router) handleComfyUIIngestJSON(w http.ResponseWriter, req *http.Request) {
	var payload ingestRequestJSON
	dec := json.NewDecoder(io.LimitReader(req.Body, 10<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, ingestResponse{Status: "ERROR", Error: "invalid json: " + err.Error()})
		return
	}
	if strings.TrimSpace(payload.TaskID) == "" {
		writeJSON(w, http.StatusBadRequest, ingestResponse{Status: "ERROR", Error: "task_id required"})
		return
	}
	kind, err := parseIngestKind(payload.Kind)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, ingestResponse{Status: "ERROR", Error: err.Error()})
		return
	}
	if payload.Provenance == nil {
		writeJSON(w, http.StatusBadRequest, ingestResponse{Status: "ERROR", Error: "provenance required"})
		return
	}
	if err := validateProvenance(payload.Provenance); err != nil {
		writeJSON(w, http.StatusBadRequest, ingestResponse{Status: "ERROR", Error: "invalid provenance: " + err.Error()})
		return
	}

	assetID := strings.TrimSpace(payload.AssetID)
	if assetID == "" {
		assetID = uuid.NewString()
	}
	if _, err := uuid.Parse(assetID); err != nil {
		writeJSON(w, http.StatusBadRequest, ingestResponse{Status: "ERROR", Error: "asset_id must be uuid"})
		return
	}

	// Ensure asset exists (required for ingest_receipts FK).
	if err := r.ensureAssetExists(req.Context(), assetID, payload.Provenance); err != nil {
		writeJSON(w, http.StatusInternalServerError, ingestResponse{TaskID: payload.TaskID, AssetID: assetID, Status: "ERROR", Error: err.Error()})
		return
	}

	begin, err := r.cfg.Metadata.BeginIngest(req.Context(), &metadatav1.BeginIngestRequest{
		TaskId:  payload.TaskID,
		AssetId: assetID,
		Kind:    kind,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, ingestResponse{TaskID: payload.TaskID, AssetID: assetID, Status: "ERROR", Error: "begin ingest: " + err.Error()})
		return
	}
	if begin != nil && !begin.ShouldProcess {
		res := r.buildDuplicateIngestResponse(req.Context(), payload.TaskID, assetID)
		writeJSON(w, http.StatusOK, res)
		return
	}

	objKey, reader, size, contentType, provHash, finishErr := r.prepareAndUpload(req.Context(), assetID, kind, payload.Provenance, payload.FilePath, payload.StepNumber, nil)
	if finishErr != nil {
		_, _ = r.cfg.Metadata.FinishIngest(req.Context(), &metadatav1.FinishIngestRequest{
			TaskId:       payload.TaskID,
			AssetId:      assetID,
			Kind:         kind,
			Success:      false,
			ErrorMessage: finishErr.Error(),
		})
		writeJSON(w, http.StatusInternalServerError, ingestResponse{TaskID: payload.TaskID, AssetID: assetID, Status: "ERROR", Error: finishErr.Error()})
		return
	}
	if reader != nil {
		_ = reader.Close()
	}

	objectURI := r.publicObjectURL(objKey)
	if _, err := r.cfg.Metadata.FinishIngest(req.Context(), &metadatav1.FinishIngestRequest{
		TaskId:         payload.TaskID,
		AssetId:        assetID,
		Kind:           kind,
		Success:        true,
		ObjectUri:      objectURI,
		ProvenanceHash: provHash,
	}); err != nil {
		writeJSON(w, http.StatusInternalServerError, ingestResponse{TaskID: payload.TaskID, AssetID: assetID, Status: "ERROR", Error: "finish ingest: " + err.Error()})
		return
	}

	// Upsert asset fields (non-empty only).
	if err := r.upsertAssetIngest(req.Context(), assetID, kind, payload.Provenance, objectURI, provHash, contentType, size); err != nil {
		writeJSON(w, http.StatusInternalServerError, ingestResponse{TaskID: payload.TaskID, AssetID: assetID, Status: "ERROR", Error: err.Error()})
		return
	}

	contentURI := ""
	if kind == metadatav1.IngestKind_INGEST_KIND_IMAGE {
		contentURI = objectURI
	}
	writeJSON(w, http.StatusOK, ingestResponse{
		TaskID:         payload.TaskID,
		AssetID:        assetID,
		Status:         "OK",
		ContentURI:     contentURI,
		ProvenanceHash: provHash,
	})
}

func (r *Router) handleComfyUIIngestMultipart(w http.ResponseWriter, req *http.Request) {
	// 512MB is enough for png + pt latents for MVP.
	if err := req.ParseMultipartForm(512 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, ingestResponse{Status: "ERROR", Error: "parse multipart: " + err.Error()})
		return
	}
	taskID := strings.TrimSpace(req.FormValue("task_id"))
	if taskID == "" {
		writeJSON(w, http.StatusBadRequest, ingestResponse{Status: "ERROR", Error: "task_id required"})
		return
	}
	assetID := strings.TrimSpace(req.FormValue("asset_id"))
	if assetID == "" {
		assetID = uuid.NewString()
	}
	if _, err := uuid.Parse(assetID); err != nil {
		writeJSON(w, http.StatusBadRequest, ingestResponse{TaskID: taskID, AssetID: assetID, Status: "ERROR", Error: "asset_id must be uuid"})
		return
	}
	kind, err := parseIngestKind(req.FormValue("kind"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, ingestResponse{TaskID: taskID, AssetID: assetID, Status: "ERROR", Error: err.Error()})
		return
	}
	var prov map[string]any
	if err := json.Unmarshal([]byte(req.FormValue("provenance")), &prov); err != nil || prov == nil {
		writeJSON(w, http.StatusBadRequest, ingestResponse{TaskID: taskID, AssetID: assetID, Status: "ERROR", Error: "provenance required (as json string)"})
		return
	}
	if err := validateProvenance(prov); err != nil {
		writeJSON(w, http.StatusBadRequest, ingestResponse{TaskID: taskID, AssetID: assetID, Status: "ERROR", Error: "invalid provenance: " + err.Error()})
		return
	}
	stepNumber := 0
	if v := strings.TrimSpace(req.FormValue("step_number")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			stepNumber = n
		}
	}

	if err := r.ensureAssetExists(req.Context(), assetID, prov); err != nil {
		writeJSON(w, http.StatusInternalServerError, ingestResponse{TaskID: taskID, AssetID: assetID, Status: "ERROR", Error: err.Error()})
		return
	}

	begin, err := r.cfg.Metadata.BeginIngest(req.Context(), &metadatav1.BeginIngestRequest{
		TaskId:  taskID,
		AssetId: assetID,
		Kind:    kind,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, ingestResponse{TaskID: taskID, AssetID: assetID, Status: "ERROR", Error: "begin ingest: " + err.Error()})
		return
	}
	if begin != nil && !begin.ShouldProcess {
		res := r.buildDuplicateIngestResponse(req.Context(), taskID, assetID)
		writeJSON(w, http.StatusOK, res)
		return
	}

	f, hdr, err := req.FormFile("file")
	if err != nil && kind != metadatav1.IngestKind_INGEST_KIND_PROVENANCE {
		_, _ = r.cfg.Metadata.FinishIngest(req.Context(), &metadatav1.FinishIngestRequest{
			TaskId:       taskID,
			AssetId:      assetID,
			Kind:         kind,
			Success:      false,
			ErrorMessage: "missing file",
		})
		writeJSON(w, http.StatusBadRequest, ingestResponse{TaskID: taskID, AssetID: assetID, Status: "ERROR", Error: "file required"})
		return
	}
	if f != nil {
		defer f.Close()
	}

	objKey, reader, size, contentType, provHash, upErr := r.prepareAndUpload(req.Context(), assetID, kind, prov, "", stepNumber, func() (io.ReadCloser, int64, string, error) {
		if kind == metadatav1.IngestKind_INGEST_KIND_PROVENANCE {
			return nil, 0, "application/json", nil
		}
		if hdr == nil {
			return nil, 0, "", errors.New("missing file header")
		}
		ct := hdr.Header.Get("Content-Type")
		if ct == "" {
			ct = "application/octet-stream"
		}
		return f, hdr.Size, ct, nil
	})
	if upErr != nil {
		_, _ = r.cfg.Metadata.FinishIngest(req.Context(), &metadatav1.FinishIngestRequest{
			TaskId:       taskID,
			AssetId:      assetID,
			Kind:         kind,
			Success:      false,
			ErrorMessage: upErr.Error(),
		})
		writeJSON(w, http.StatusInternalServerError, ingestResponse{TaskID: taskID, AssetID: assetID, Status: "ERROR", Error: upErr.Error()})
		return
	}
	if reader != nil {
		_ = reader.Close()
	}

	objectURI := r.publicObjectURL(objKey)
	if _, err := r.cfg.Metadata.FinishIngest(req.Context(), &metadatav1.FinishIngestRequest{
		TaskId:         taskID,
		AssetId:        assetID,
		Kind:           kind,
		Success:        true,
		ObjectUri:      objectURI,
		ProvenanceHash: provHash,
	}); err != nil {
		writeJSON(w, http.StatusInternalServerError, ingestResponse{TaskID: taskID, AssetID: assetID, Status: "ERROR", Error: "finish ingest: " + err.Error()})
		return
	}

	if err := r.upsertAssetIngest(req.Context(), assetID, kind, prov, objectURI, provHash, contentType, size); err != nil {
		writeJSON(w, http.StatusInternalServerError, ingestResponse{TaskID: taskID, AssetID: assetID, Status: "ERROR", Error: err.Error()})
		return
	}

	contentURI := ""
	if kind == metadatav1.IngestKind_INGEST_KIND_IMAGE {
		contentURI = objectURI
	}
	writeJSON(w, http.StatusOK, ingestResponse{
		TaskID:         taskID,
		AssetID:        assetID,
		Status:         "OK",
		ContentURI:     contentURI,
		ProvenanceHash: provHash,
	})
}

func (r *Router) buildDuplicateIngestResponse(ctx context.Context, taskID, assetID string) ingestResponse {
	asset, err := r.cfg.Metadata.GetAsset(ctx, &metadatav1.GetAssetRequest{AssetId: assetID})
	if err != nil || asset == nil || asset.Asset == nil {
		return ingestResponse{TaskID: taskID, AssetID: assetID, Status: "DUPLICATE"}
	}
	return ingestResponse{
		TaskID:         taskID,
		AssetID:        assetID,
		Status:         "DUPLICATE",
		ContentURI:     asset.Asset.ContentUri,
		ProvenanceHash: asset.Asset.ProvenanceHash,
	}
}

func (r *Router) ensureAssetExists(ctx context.Context, assetID string, prov map[string]any) error {
	prompt, _ := prov["prompt"].(string)
	checkpoint, _ := prov["checkpoint"].(string)
	if checkpoint == "" {
		checkpoint, _ = prov["model"].(string)
	}
	_, err := r.cfg.Metadata.UpsertAsset(ctx, &metadatav1.UpsertAssetRequest{
		Asset: &metadatav1.Asset{
			Id:         assetID,
			Prompt:     strings.TrimSpace(prompt),
			ContentUri: "",
			SourceType: metadatav1.SourceType_SOURCE_TYPE_API,
			Provider:   "comfyui",
			Model:      strings.TrimSpace(checkpoint),
			Status:     metadatav1.AssetStatus_ASSET_STATUS_COMPLETED,
			CreatedAt:  time.Now().UTC().Format(time.RFC3339Nano),
			// QcStatus intentionally unspecified: do not overwrite manual decisions.
		},
	})
	return err
}

func (r *Router) upsertAssetIngest(ctx context.Context, assetID string, kind metadatav1.IngestKind, prov map[string]any, objectURI, provHash, contentType string, size int64) error {
	prompt, _ := prov["prompt"].(string)
	negative, _ := prov["negative_prompt"].(string) // not stored yet
	_ = negative
	checkpoint, _ := prov["checkpoint"].(string)
	if checkpoint == "" {
		checkpoint, _ = prov["model"].(string)
	}

	a := &metadatav1.Asset{
		Id:            assetID,
		Prompt:        strings.TrimSpace(prompt),
		ContentUri:     "",
		SourceType:     metadatav1.SourceType_SOURCE_TYPE_API,
		Provider:       "comfyui",
		Model:          strings.TrimSpace(checkpoint),
		Status:         metadatav1.AssetStatus_ASSET_STATUS_COMPLETED,
		CreatedAt:      time.Now().UTC().Format(time.RFC3339Nano),
		ProvenanceHash: provHash,
	}

	switch kind {
	case metadatav1.IngestKind_INGEST_KIND_IMAGE:
		a.ContentUri = objectURI
	case metadatav1.IngestKind_INGEST_KIND_PROVENANCE:
		a.ProvenanceUri = objectURI
	case metadatav1.IngestKind_INGEST_KIND_FINAL_LATENT:
		a.FinalLatentUri = objectURI
		a.StepLatentsPrefixUri = strings.TrimRight(r.publicObjectURL(assetID+"/latents/"), "/") + "/"
	case metadatav1.IngestKind_INGEST_KIND_STEP_LATENT:
		a.StepLatentsPrefixUri = strings.TrimRight(r.publicObjectURL(assetID+"/latents/"), "/") + "/"
	default:
	}

	_, err := r.cfg.Metadata.UpsertAsset(ctx, &metadatav1.UpsertAssetRequest{Asset: a})
	return err
}

func (r *Router) prepareAndUpload(ctx context.Context, assetID string, kind metadatav1.IngestKind, prov map[string]any, filePath string, stepNumber int, multipart func() (io.ReadCloser, int64, string, error)) (objKey string, rc io.ReadCloser, size int64, contentType string, provHash string, err error) {
	provHash, provJSON, err := provenanceHashJCS(prov)
	if err != nil {
		return "", nil, 0, "", "", err
	}

	objKey, contentType, err = objectKeyForKind(assetID, kind, stepNumber)
	if err != nil {
		return "", nil, 0, "", "", err
	}

	var body io.Reader
	size = -1

	switch kind {
	case metadatav1.IngestKind_INGEST_KIND_PROVENANCE:
		body = strings.NewReader(string(provJSON))
		size = int64(len(provJSON))
		contentType = "application/json"
	default:
		if multipart != nil {
			rc, size, contentType, err = multipart()
			if err != nil {
				return "", nil, 0, "", "", err
			}
			body = rc
		} else {
			shared := os.Getenv("COMFYUI_SHARED_DIR")
			if shared == "" {
				shared = "/comfyui"
			}
			p, err := safeJoin(shared, filePath)
			if err != nil {
				return "", nil, 0, "", "", err
			}
			f, err := os.Open(p)
			if err != nil {
				return "", nil, 0, "", "", err
			}
			fi, err := f.Stat()
			if err != nil {
				_ = f.Close()
				return "", nil, 0, "", "", err
			}
			rc = f
			body = f
			size = fi.Size()
			contentType = sniffContentType(p, kind)
		}
	}

	// Add a short content hash to make uploads traceable in logs if needed.
	sum := sha256.New()
	if seeker, ok := body.(io.ReadSeeker); ok {
		_, _ = io.CopyN(sum, seeker, 1<<20)
		_, _ = seeker.Seek(0, io.SeekStart)
	} else {
		// If it's not seekable, skip hashing.
		sum = nil
	}
	_ = sum

	_, err = r.cfg.Minio.PutObject(ctx, r.cfg.Bucket, objKey, body, size, minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		if rc != nil {
			_ = rc.Close()
		}
		return "", nil, 0, "", "", err
	}
	return objKey, rc, size, contentType, provHash, nil
}

func provenanceHashJCS(prov map[string]any) (hashHex string, provJSON []byte, err error) {
	canon, err := canonicalJSON(prov)
	if err != nil {
		return "", nil, err
	}
	h := sha3.NewLegacyKeccak256()
	_, _ = h.Write(canon)
	sum := h.Sum(nil)
	return "0x" + hex.EncodeToString(sum), canon, nil
}

// canonicalJSON implements a deterministic JSON serialization suitable for hashing.
// It sorts object keys and preserves number tokens via json.Number (UseNumber).
//
// This is not a full RFC8785 implementation for arbitrary IEEE754 edge-cases, but is stable
// for our provenance payloads and does not rely on external dependencies.
func canonicalJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := writeCanon(&buf, parsed); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeCanon(w *bytes.Buffer, v any) error {
	switch t := v.(type) {
	case nil:
		w.WriteString("null")
		return nil
	case bool:
		if t {
			w.WriteString("true")
		} else {
			w.WriteString("false")
		}
		return nil
	case string:
		b, _ := json.Marshal(t)
		w.Write(b)
		return nil
	case json.Number:
		// Preserve token representation; validate it's a number.
		if _, err := t.Float64(); err != nil {
			return err
		}
		w.WriteString(t.String())
		return nil
	case float64:
		// Should not happen with UseNumber, but handle anyway.
		b, _ := json.Marshal(t)
		w.Write(b)
		return nil
	case []any:
		w.WriteByte('[')
		for i := range t {
			if i > 0 {
				w.WriteByte(',')
			}
			if err := writeCanon(w, t[i]); err != nil {
				return err
			}
		}
		w.WriteByte(']')
		return nil
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		w.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				w.WriteByte(',')
			}
			kb, _ := json.Marshal(k)
			w.Write(kb)
			w.WriteByte(':')
			if err := writeCanon(w, t[k]); err != nil {
				return err
			}
		}
		w.WriteByte('}')
		return nil
	default:
		// Accept map[string]interface{} etc after decoding.
		if m, ok := t.(map[string]interface{}); ok {
			m2 := make(map[string]any, len(m))
			for k, v2 := range m {
				m2[k] = v2
			}
			return writeCanon(w, m2)
		}
		if s, ok := t.(fmt.Stringer); ok {
			b, _ := json.Marshal(s.String())
			w.Write(b)
			return nil
		}
		b, err := json.Marshal(t)
		if err != nil {
			return err
		}
		// As last resort, decode again with UseNumber and write canonical form.
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		var parsed any
		if err := dec.Decode(&parsed); err != nil {
			return err
		}
		return writeCanon(w, parsed)
	}
}

func parseIngestKind(s string) (metadatav1.IngestKind, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "image":
		return metadatav1.IngestKind_INGEST_KIND_IMAGE, nil
	case "final_latent":
		return metadatav1.IngestKind_INGEST_KIND_FINAL_LATENT, nil
	case "step_latent":
		return metadatav1.IngestKind_INGEST_KIND_STEP_LATENT, nil
	case "provenance":
		return metadatav1.IngestKind_INGEST_KIND_PROVENANCE, nil
	default:
		return metadatav1.IngestKind_INGEST_KIND_UNSPECIFIED, errors.New("invalid kind")
	}
}

func validateProvenance(prov map[string]any) error {
	// MVP: keep validation minimal; provenance schema is intentionally flexible during early dogfooding.
	// checkpoint (preferred) or model is required to make provenance meaningful.
	cp, _ := prov["checkpoint"].(string)
	if strings.TrimSpace(cp) == "" {
		m, _ := prov["model"].(string)
		if strings.TrimSpace(m) == "" {
			return errors.New("checkpoint (or model) is required")
		}
	}
	return nil
}

func objectKeyForKind(assetID string, kind metadatav1.IngestKind, stepNumber int) (string, string, error) {
	switch kind {
	case metadatav1.IngestKind_INGEST_KIND_IMAGE:
		return assetID + "/image.png", "image/png", nil
	case metadatav1.IngestKind_INGEST_KIND_FINAL_LATENT:
		return assetID + "/latents/final_latent.pt", "application/octet-stream", nil
	case metadatav1.IngestKind_INGEST_KIND_STEP_LATENT:
		if stepNumber <= 0 {
			stepNumber = 0
		}
		return fmt.Sprintf("%s/latents/step_%03d.pt", assetID, stepNumber), "application/octet-stream", nil
	case metadatav1.IngestKind_INGEST_KIND_PROVENANCE:
		return assetID + "/provenance/provenance.json", "application/json", nil
	default:
		return "", "", errors.New("unknown kind")
	}
}

func sniffContentType(path string, kind metadatav1.IngestKind) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch kind {
	case metadatav1.IngestKind_INGEST_KIND_IMAGE:
		if ext == ".png" {
			return "image/png"
		}
		return "application/octet-stream"
	default:
		return "application/octet-stream"
	}
}

func safeJoin(root, rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return "", errors.New("file_path required")
	}
	rel = filepath.ToSlash(rel)
	if strings.Contains(rel, "..") {
		return "", errors.New("invalid file_path")
	}
	// Allow "output/..." etc, but never absolute.
	rel = strings.TrimLeft(rel, "/")
	p := filepath.Join(root, filepath.FromSlash(rel))
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absP, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(strings.ToLower(absP), strings.ToLower(absRoot)+string(os.PathSeparator)) && strings.ToLower(absP) != strings.ToLower(absRoot) {
		return "", errors.New("file_path escapes shared dir")
	}
	return absP, nil
}

func (r *Router) publicObjectURL(objectKey string) string {
	base := strings.TrimRight(r.cfg.PublicBaseURL, "/")
	return fmt.Sprintf("%s/%s/%s", base, r.cfg.Bucket, strings.TrimLeft(objectKey, "/"))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func mustInt(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func stableTaskID(taskID string) string {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return uuid.NewString()
	}
	return taskID
}

func stableAssetID(assetID string) string {
	assetID = strings.TrimSpace(assetID)
	if assetID == "" {
		return uuid.NewString()
	}
	return assetID
}

func contentDigestForReader(r io.Reader) string {
	h := sha256.New()
	_, _ = io.Copy(h, io.LimitReader(r, 8<<20))
	return hex.EncodeToString(h.Sum(nil))
}

func deterministicID(taskID, assetID string, kind metadatav1.IngestKind) string {
	s := fmt.Sprintf("%s|%s|%d", taskID, assetID, int(kind))
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}

func parseStepNumberFromPath(p string) int {
	base := filepath.Base(p)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	parts := strings.Split(base, "_")
	if len(parts) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(parts[len(parts)-1])
	return n
}

func mustUUID(s string) string {
	if _, err := uuid.Parse(s); err == nil {
		return s
	}
	return uuid.NewString()
}
