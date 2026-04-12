package server

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	metadatav1 "ainft.local/contracts/gen/metadata/v1"
	"github.com/minio/minio-go/v7"
	"golang.org/x/crypto/sha3"
)

type revealPlanResponse struct {
	Algo           string `json:"algo"`
	AssetID        string `json:"asset_id"`
	ProvenanceHash string `json:"provenance_hash"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	Focal          struct {
		U  float64 `json:"u"`
		V  float64 `json:"v"`
		CX int     `json:"cx"`
		CY int     `json:"cy"`
	} `json:"focal"`
	Stages []revealStage `json:"stages"`
}

type revealStage struct {
	MinConfirmations int     `json:"min_confirmations"`
	VisibleFraction  float64 `json:"visible_fraction"`
	CropBox          cropBox `json:"crop_box"`
}

type cropBox struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// v3.2.1 fixed schedule (source-of-truth in modules.yaml / token metadata JSON).
var revealConfirmations = []int{1, 25, 60, 90}
var revealVisible = []float64{1.00, 0.70, 0.35, 0.15}

func (r *Router) handleRevealPlan(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := req.URL.Query()
	assetID := strings.TrimSpace(q.Get("asset_id"))
	if assetID == "" {
		http.Error(w, "asset_id required", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(req.Context(), 15*time.Second)
	defer cancel()

	got, err := r.cfg.Metadata.GetAsset(ctx, &metadatav1.GetAssetRequest{AssetId: assetID})
	if err != nil || got == nil || got.Asset == nil {
		http.Error(w, "asset not found", http.StatusNotFound)
		return
	}
	provHash := strings.TrimSpace(got.Asset.ProvenanceHash)
	if provHash == "" {
		http.Error(w, "asset.provenance_hash missing", http.StatusBadRequest)
		return
	}

	width := parseInt(q.Get("width"))
	height := parseInt(q.Get("height"))
	if width <= 0 || height <= 0 {
		// Auto-detect from MinIO object (standard layout).
		w2, h2, derr := r.detectImageSizeFromMinIO(ctx, assetID)
		if derr != nil {
			http.Error(w, "width/height required (image not available for auto-detect)", http.StatusBadRequest)
			return
		}
		width, height = w2, h2
	}

	seed, err := parseBytes32Hex(provHash)
	if err != nil {
		http.Error(w, "invalid provenance_hash", http.StatusBadRequest)
		return
	}
	u, v := focalUV(seed)
	cx := int(math.Round(u * float64(width-1)))
	cy := int(math.Round(v * float64(height-1)))

	var resp revealPlanResponse
	resp.Algo = "ainft_reveal_v1"
	resp.AssetID = assetID
	resp.ProvenanceHash = "0x" + hex.EncodeToString(seed[:])
	resp.Width = width
	resp.Height = height
	resp.Focal.U = u
	resp.Focal.V = v
	resp.Focal.CX = cx
	resp.Focal.CY = cy

	for i := range revealConfirmations {
		f := revealVisible[i]
		box := cropFor(width, height, cx, cy, f)
		resp.Stages = append(resp.Stages, revealStage{
			MinConfirmations: revealConfirmations[i],
			VisibleFraction:  f,
			CropBox:          box,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (r *Router) detectImageSizeFromMinIO(ctx context.Context, assetID string) (int, int, error) {
	key := strings.TrimLeft(assetID+"/image.png", "/")
	obj, err := r.cfg.Minio.GetObject(ctx, r.cfg.Bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return 0, 0, err
	}
	defer obj.Close()

	cfg, _, err := image.DecodeConfig(io.LimitReader(obj, 8<<20))
	if err != nil {
		return 0, 0, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, errors.New("invalid image size")
	}
	return cfg.Width, cfg.Height, nil
}

func focalUV(seed [32]byte) (u float64, v float64) {
	u16 := uint16FromKeccak(seed, "focal_u")
	v16 := uint16FromKeccak(seed, "focal_v")
	u = float64(u16) / 65535.0
	v = float64(v16) / 65535.0
	return u, v
}

func uint16FromKeccak(seed [32]byte, label string) uint16 {
	h := sha3.NewLegacyKeccak256()
	_, _ = h.Write(seed[:])
	_, _ = h.Write([]byte(label))
	sum := h.Sum(nil)
	return binary.BigEndian.Uint16(sum[:2])
}

func cropFor(w, h, cx, cy int, visibleFraction float64) cropBox {
	if visibleFraction <= 0 {
		visibleFraction = 0.01
	}
	if visibleFraction > 1 {
		visibleFraction = 1
	}
	bw := int(math.Round(float64(w) * visibleFraction))
	bh := int(math.Round(float64(h) * visibleFraction))
	if bw < 1 {
		bw = 1
	}
	if bh < 1 {
		bh = 1
	}
	if bw > w {
		bw = w
	}
	if bh > h {
		bh = h
	}

	x0 := cx - bw/2
	y0 := cy - bh/2
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x0+bw > w {
		x0 = w - bw
	}
	if y0+bh > h {
		y0 = h - bh
	}
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	return cropBox{X: x0, Y: y0, W: bw, H: bh}
}

func parseBytes32Hex(hx string) ([32]byte, error) {
	var out [32]byte
	hx = strings.TrimSpace(hx)
	hx = strings.TrimPrefix(hx, "0x")
	b, err := hex.DecodeString(hx)
	if err != nil {
		return out, err
	}
	if len(b) != 32 {
		return out, errors.New("expected 32 bytes")
	}
	copy(out[:], b)
	return out, nil
}

func parseInt(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	n, _ := strconv.Atoi(s)
	return n
}
