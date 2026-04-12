package server

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	metadatav1 "ainft.local/contracts/gen/metadata/v1"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Metadata struct {
	metadatav1.UnimplementedMetadataServiceServer
	pool *pgxpool.Pool
}

func NewMetadata(pool *pgxpool.Pool) *Metadata {
	return &Metadata{pool: pool}
}

func (m *Metadata) CreateAsset(ctx context.Context, req *metadatav1.CreateAssetRequest) (*metadatav1.CreateAssetResponse, error) {
	if req.Asset == nil || req.Asset.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "asset with id required")
	}
	if _, err := uuid.Parse(req.Asset.Id); err != nil {
		return nil, status.Error(codes.InvalidArgument, "asset.id must be a UUID")
	}
	a := req.Asset
	st := assetStatusToDB(a.Status)
	src := sourceTypeToDB(a.SourceType)
	created := time.Now().UTC()
	if a.CreatedAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, a.CreatedAt); err == nil {
			created = t.UTC()
		} else if t, err := time.Parse(time.RFC3339, a.CreatedAt); err == nil {
			created = t.UTC()
		}
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO assets (id, prompt, content_uri, source_type, provider, model, status, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, a.Id, a.Prompt, a.ContentUri, src, a.Provider, a.Model, st, created)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert asset: %v", err)
	}

	for _, tagIn := range req.InitialTags {
		tagID := uuid.New().String()
		ts := tagSourceToDB(tagIn.Source)
		_, err := tx.Exec(ctx, `
			INSERT INTO tags (id, asset_id, value, confidence, source)
			VALUES ($1,$2,$3,$4,$5)
		`, tagID, a.Id, tagIn.Value, tagIn.Confidence, ts)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert tag: %v", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	out := protoAsset(a.Id, a.Prompt, a.ContentUri, a.SourceType, a.Provider, a.Model, a.Status, created)
	return &metadatav1.CreateAssetResponse{Asset: out}, nil
}

func (m *Metadata) UpsertAsset(ctx context.Context, req *metadatav1.UpsertAssetRequest) (*metadatav1.UpsertAssetResponse, error) {
	if req.Asset == nil || req.Asset.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "asset with id required")
	}
	if _, err := uuid.Parse(req.Asset.Id); err != nil {
		return nil, status.Error(codes.InvalidArgument, "asset.id must be a UUID")
	}
	a := req.Asset

	st := assetStatusToDB(a.Status)
	src := sourceTypeToDB(a.SourceType)
	qc := qcStatusToDB(a.QcStatus)
	updateQC := a.QcStatus != metadatav1.QCStatus_QC_STATUS_UNSPECIFIED
	created := time.Now().UTC()
	if a.CreatedAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, a.CreatedAt); err == nil {
			created = t.UTC()
		} else if t, err := time.Parse(time.RFC3339, a.CreatedAt); err == nil {
			created = t.UTC()
		}
	}

	_, err := m.pool.Exec(ctx, `
		INSERT INTO assets (
			id, prompt, content_uri, source_type, provider, model, status, created_at,
			qc_status, provenance_hash, provenance_uri, final_latent_uri, step_latents_prefix_uri, workflow_uri
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (id) DO UPDATE SET
			prompt = CASE WHEN EXCLUDED.prompt <> '' THEN EXCLUDED.prompt ELSE assets.prompt END,
			content_uri = CASE WHEN EXCLUDED.content_uri <> '' THEN EXCLUDED.content_uri ELSE assets.content_uri END,
			source_type = EXCLUDED.source_type,
			provider = CASE WHEN EXCLUDED.provider <> '' THEN EXCLUDED.provider ELSE assets.provider END,
			model = CASE WHEN EXCLUDED.model <> '' THEN EXCLUDED.model ELSE assets.model END,
			status = EXCLUDED.status,
			qc_status = CASE WHEN $15 THEN EXCLUDED.qc_status ELSE assets.qc_status END,
			provenance_hash = COALESCE(EXCLUDED.provenance_hash, assets.provenance_hash),
			provenance_uri = COALESCE(EXCLUDED.provenance_uri, assets.provenance_uri),
			final_latent_uri = COALESCE(EXCLUDED.final_latent_uri, assets.final_latent_uri),
			step_latents_prefix_uri = COALESCE(EXCLUDED.step_latents_prefix_uri, assets.step_latents_prefix_uri),
			workflow_uri = COALESCE(EXCLUDED.workflow_uri, assets.workflow_uri)
	`, a.Id, a.Prompt, a.ContentUri, src, a.Provider, a.Model, st, created,
		qc, nullIfEmpty(a.ProvenanceHash), nullIfEmpty(a.ProvenanceUri), nullIfEmpty(a.FinalLatentUri),
		nullIfEmpty(a.StepLatentsPrefixUri), nullIfEmpty(a.WorkflowUri),
		updateQC,
	)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "upsert asset: %v", err)
	}

	out := protoAssetEx(a.Id, a.Prompt, a.ContentUri, a.SourceType, a.Provider, a.Model, a.Status, created,
		a.QcStatus, a.ProvenanceHash, a.ProvenanceUri, a.FinalLatentUri, a.StepLatentsPrefixUri, a.WorkflowUri)
	return &metadatav1.UpsertAssetResponse{Asset: out}, nil
}

func (m *Metadata) GetAsset(ctx context.Context, req *metadatav1.GetAssetRequest) (*metadatav1.GetAssetResponse, error) {
	if req.AssetId == "" {
		return nil, status.Error(codes.InvalidArgument, "asset_id required")
	}
	row := m.pool.QueryRow(ctx, `
		SELECT id, prompt, content_uri, source_type, provider, model, status, created_at,
		       qc_status, provenance_hash, provenance_uri, final_latent_uri, step_latents_prefix_uri, workflow_uri
		FROM assets WHERE id = $1
	`, req.AssetId)
	var id, prompt, contentURI, src, provider, model, st string
	var createdAt time.Time
	var qcSt string
	var provHash, provURI, finalLatentURI, stepPrefixURI, workflowURI sql.NullString
	if err := row.Scan(&id, &prompt, &contentURI, &src, &provider, &model, &st, &createdAt, &qcSt, &provHash, &provURI, &finalLatentURI, &stepPrefixURI, &workflowURI); err != nil {
		if err == pgx.ErrNoRows {
			return nil, status.Error(codes.NotFound, "asset not found")
		}
		return nil, status.Errorf(codes.Internal, "get asset: %v", err)
	}

	tags, err := m.listTags(ctx, req.AssetId)
	if err != nil {
		return nil, err
	}
	ann, err := m.listAnnotations(ctx, req.AssetId)
	if err != nil {
		return nil, err
	}

	return &metadatav1.GetAssetResponse{
		Asset: rowToAssetEx(id, prompt, contentURI, src, provider, model, st, createdAt, qcSt,
			nsv(provHash), nsv(provURI), nsv(finalLatentURI), nsv(stepPrefixURI), nsv(workflowURI)),
		Tags:         tags,
		Annotations:  ann,
	}, nil
}

func (m *Metadata) ListAssets(ctx context.Context, req *metadatav1.ListAssetsRequest) (*metadatav1.ListAssetsResponse, error) {
	limit := int(req.Limit)
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	offset := 0
	if req.PageToken != "" {
		b, err := base64.RawURLEncoding.DecodeString(req.PageToken)
		if err == nil {
			var payload struct {
				O int `json:"o"`
			}
			if json.Unmarshal(b, &payload) == nil {
				offset = payload.O
			}
		}
	}

	rows, err := m.pool.Query(ctx, `
		SELECT id, prompt, content_uri, source_type, provider, model, status, created_at,
		       qc_status, provenance_hash, provenance_uri, final_latent_uri, step_latents_prefix_uri, workflow_uri
		FROM assets ORDER BY created_at DESC LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list: %v", err)
	}
	defer rows.Close()

	var list []*metadatav1.Asset
	for rows.Next() {
		var id, prompt, contentURI, src, provider, model, st string
		var createdAt time.Time
		var qcSt string
		var provHash, provURI, finalLatentURI, stepPrefixURI, workflowURI sql.NullString
		if err := rows.Scan(&id, &prompt, &contentURI, &src, &provider, &model, &st, &createdAt, &qcSt, &provHash, &provURI, &finalLatentURI, &stepPrefixURI, &workflowURI); err != nil {
			return nil, err
		}
		list = append(list, rowToAssetEx(id, prompt, contentURI, src, provider, model, st, createdAt, qcSt,
			nsv(provHash), nsv(provURI), nsv(finalLatentURI), nsv(stepPrefixURI), nsv(workflowURI)))
	}

	next := ""
	if len(list) == limit {
		payload, _ := json.Marshal(struct {
			O int `json:"o"`
		}{O: offset + limit})
		next = base64.RawURLEncoding.EncodeToString(payload)
	}

	return &metadatav1.ListAssetsResponse{Assets: list, NextPageToken: next}, nil
}

func (m *Metadata) AddAnnotation(ctx context.Context, req *metadatav1.AddAnnotationRequest) (*metadatav1.AddAnnotationResponse, error) {
	if req.AssetId == "" || req.Text == "" || req.CreatedBy == "" {
		return nil, status.Error(codes.InvalidArgument, "asset_id, text, created_by required")
	}
	typ := req.Type
	if typ == "" {
		typ = "note"
	}
	id := uuid.New().String()
	created := time.Now().UTC()
	_, err := m.pool.Exec(ctx, `
		INSERT INTO annotations (id, asset_id, type, text, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, id, req.AssetId, typ, req.Text, req.CreatedBy, created)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23503" {
			return nil, status.Error(codes.NotFound, "asset not found")
		}
		return nil, status.Errorf(codes.Internal, "insert annotation: %v", err)
	}
	return &metadatav1.AddAnnotationResponse{
		Annotation: &metadatav1.Annotation{
			Id:        id,
			AssetId:   req.AssetId,
			Type:      typ,
			Text:      req.Text,
			CreatedBy: req.CreatedBy,
			CreatedAt: created.Format(time.RFC3339Nano),
		},
	}, nil
}

func (m *Metadata) AddTag(ctx context.Context, req *metadatav1.AddTagRequest) (*metadatav1.AddTagResponse, error) {
	if req.AssetId == "" || req.Value == "" {
		return nil, status.Error(codes.InvalidArgument, "asset_id and value required")
	}
	src := req.Source
	if src == metadatav1.TagSource_TAG_SOURCE_UNSPECIFIED {
		src = metadatav1.TagSource_TAG_SOURCE_MANUAL
	}
	id := uuid.New().String()
	_, err := m.pool.Exec(ctx, `
		INSERT INTO tags (id, asset_id, value, confidence, source)
		VALUES ($1,$2,$3,$4,$5)
	`, id, req.AssetId, req.Value, req.Confidence, tagSourceToDB(src))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert tag: %v", err)
	}
	return &metadatav1.AddTagResponse{
		Tag: &metadatav1.Tag{
			Id:         id,
			AssetId:    req.AssetId,
			Value:      req.Value,
			Confidence: req.Confidence,
			Source:     src,
		},
	}, nil
}

func (m *Metadata) ListAnnotations(ctx context.Context, req *metadatav1.ListAnnotationsRequest) (*metadatav1.ListAnnotationsResponse, error) {
	ann, err := m.listAnnotations(ctx, req.AssetId)
	if err != nil {
		return nil, err
	}
	return &metadatav1.ListAnnotationsResponse{Annotations: ann}, nil
}

func (m *Metadata) ListTags(ctx context.Context, req *metadatav1.ListTagsRequest) (*metadatav1.ListTagsResponse, error) {
	tags, err := m.listTags(ctx, req.AssetId)
	if err != nil {
		return nil, err
	}
	return &metadatav1.ListTagsResponse{Tags: tags}, nil
}

func (m *Metadata) listTags(ctx context.Context, assetID string) ([]*metadatav1.Tag, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT id, asset_id, value, confidence, source FROM tags WHERE asset_id = $1 ORDER BY value
	`, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*metadatav1.Tag
	for rows.Next() {
		var id, aid, value, src string
		var conf sql.NullFloat64
		if err := rows.Scan(&id, &aid, &value, &conf, &src); err != nil {
			return nil, err
		}
		t := &metadatav1.Tag{Id: id, AssetId: aid, Value: value, Source: tagSourceFromDB(src)}
		if conf.Valid {
			t.Confidence = conf.Float64
		}
		out = append(out, t)
	}
	return out, nil
}

func (m *Metadata) listAnnotations(ctx context.Context, assetID string) ([]*metadatav1.Annotation, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT id, asset_id, type, text, created_by, created_at FROM annotations WHERE asset_id = $1 ORDER BY created_at
	`, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*metadatav1.Annotation
	for rows.Next() {
		var id, aid, typ, text, createdBy string
		var createdAt time.Time
		if err := rows.Scan(&id, &aid, &typ, &text, &createdBy, &createdAt); err != nil {
			return nil, err
		}
		out = append(out, &metadatav1.Annotation{
			Id:        id,
			AssetId:   aid,
			Type:      typ,
			Text:      text,
			CreatedBy: createdBy,
			CreatedAt: createdAt.Format(time.RFC3339Nano),
		})
	}
	return out, nil
}

func rowToAssetEx(id, prompt, contentURI, src, provider, model, st string, createdAt time.Time, qcSt string, provHash, provURI, finalLatentURI, stepPrefixURI, workflowURI string) *metadatav1.Asset {
	return protoAssetEx(id, prompt, contentURI, sourceTypeFromDB(src), provider, model, assetStatusFromDB(st), createdAt,
		qcStatusFromDB(qcSt), provHash, provURI, finalLatentURI, stepPrefixURI, workflowURI)
}

func protoAsset(id, prompt, contentURI string, st metadatav1.SourceType, provider, model string, status metadatav1.AssetStatus, createdAt time.Time) *metadatav1.Asset {
	return protoAssetEx(id, prompt, contentURI, st, provider, model, status, createdAt,
		metadatav1.QCStatus_QC_STATUS_PENDING, "", "", "", "", "")
}

func protoAssetEx(id, prompt, contentURI string, st metadatav1.SourceType, provider, model string, status metadatav1.AssetStatus, createdAt time.Time,
	qc metadatav1.QCStatus, provHash, provURI, finalLatentURI, stepPrefixURI, workflowURI string) *metadatav1.Asset {
	return &metadatav1.Asset{
		Id:                  id,
		Prompt:              prompt,
		ContentUri:           contentURI,
		SourceType:           st,
		Provider:             provider,
		Model:                model,
		Status:               status,
		CreatedAt:            createdAt.Format(time.RFC3339Nano),
		QcStatus:             qc,
		ProvenanceHash:       provHash,
		ProvenanceUri:        provURI,
		FinalLatentUri:       finalLatentURI,
		StepLatentsPrefixUri: stepPrefixURI,
		WorkflowUri:          workflowURI,
	}
}

func assetStatusToDB(s metadatav1.AssetStatus) string {
	switch s {
	case metadatav1.AssetStatus_ASSET_STATUS_PENDING:
		return "pending"
	case metadatav1.AssetStatus_ASSET_STATUS_COMPLETED:
		return "completed"
	case metadatav1.AssetStatus_ASSET_STATUS_FAILED:
		return "failed"
	default:
		return "completed"
	}
}

func assetStatusFromDB(s string) metadatav1.AssetStatus {
	switch strings.ToLower(s) {
	case "pending":
		return metadatav1.AssetStatus_ASSET_STATUS_PENDING
	case "failed":
		return metadatav1.AssetStatus_ASSET_STATUS_FAILED
	case "completed":
		return metadatav1.AssetStatus_ASSET_STATUS_COMPLETED
	default:
		return metadatav1.AssetStatus_ASSET_STATUS_UNSPECIFIED
	}
}

func sourceTypeToDB(s metadatav1.SourceType) string {
	switch s {
	case metadatav1.SourceType_SOURCE_TYPE_API:
		return "api"
	case metadatav1.SourceType_SOURCE_TYPE_MOCK:
		return "mock"
	default:
		return "api"
	}
}

func sourceTypeFromDB(s string) metadatav1.SourceType {
	switch strings.ToLower(s) {
	case "mock":
		return metadatav1.SourceType_SOURCE_TYPE_MOCK
	case "api":
		return metadatav1.SourceType_SOURCE_TYPE_API
	default:
		return metadatav1.SourceType_SOURCE_TYPE_UNSPECIFIED
	}
}

func tagSourceToDB(s metadatav1.TagSource) string {
	switch s {
	case metadatav1.TagSource_TAG_SOURCE_AUTO:
		return "auto"
	case metadatav1.TagSource_TAG_SOURCE_MANUAL:
		return "manual"
	default:
		return "manual"
	}
}

func tagSourceFromDB(s string) metadatav1.TagSource {
	switch strings.ToLower(s) {
	case "auto":
		return metadatav1.TagSource_TAG_SOURCE_AUTO
	case "manual":
		return metadatav1.TagSource_TAG_SOURCE_MANUAL
	default:
		return metadatav1.TagSource_TAG_SOURCE_UNSPECIFIED
	}
}

func qcStatusToDB(s metadatav1.QCStatus) string {
	switch s {
	case metadatav1.QCStatus_QC_STATUS_APPROVED:
		return "approved"
	case metadatav1.QCStatus_QC_STATUS_REJECTED:
		return "rejected"
	case metadatav1.QCStatus_QC_STATUS_PENDING:
		return "pending"
	default:
		return "pending"
	}
}

func qcStatusFromDB(s string) metadatav1.QCStatus {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "approved":
		return metadatav1.QCStatus_QC_STATUS_APPROVED
	case "rejected":
		return metadatav1.QCStatus_QC_STATUS_REJECTED
	case "pending":
		return metadatav1.QCStatus_QC_STATUS_PENDING
	default:
		return metadatav1.QCStatus_QC_STATUS_UNSPECIFIED
	}
}

func ingestKindToDB(k metadatav1.IngestKind) (string, error) {
	switch k {
	case metadatav1.IngestKind_INGEST_KIND_IMAGE:
		return "image", nil
	case metadatav1.IngestKind_INGEST_KIND_FINAL_LATENT:
		return "final_latent", nil
	case metadatav1.IngestKind_INGEST_KIND_STEP_LATENT:
		return "step_latent", nil
	case metadatav1.IngestKind_INGEST_KIND_PROVENANCE:
		return "provenance", nil
	default:
		return "", fmt.Errorf("unknown ingest kind %v", k)
	}
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func nsv(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

func (m *Metadata) ApproveAsset(ctx context.Context, req *metadatav1.ApproveAssetRequest) (*metadatav1.ApproveAssetResponse, error) {
	if req.AssetId == "" || strings.TrimSpace(req.ApprovedBy) == "" {
		return nil, status.Error(codes.InvalidArgument, "asset_id and approved_by required")
	}
	ct, err := m.pool.Exec(ctx, `
		UPDATE assets SET qc_status='approved', qc_by=$2, qc_at=NOW()
		WHERE id=$1
	`, req.AssetId, strings.TrimSpace(req.ApprovedBy))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "approve: %v", err)
	}
	if ct.RowsAffected() == 0 {
		return nil, status.Error(codes.NotFound, "asset not found")
	}
	got, err := m.GetAsset(ctx, &metadatav1.GetAssetRequest{AssetId: req.AssetId})
	if err != nil {
		return nil, err
	}
	return &metadatav1.ApproveAssetResponse{Asset: got.Asset}, nil
}

func (m *Metadata) RejectAsset(ctx context.Context, req *metadatav1.RejectAssetRequest) (*metadatav1.RejectAssetResponse, error) {
	if req.AssetId == "" || strings.TrimSpace(req.RejectedBy) == "" {
		return nil, status.Error(codes.InvalidArgument, "asset_id and rejected_by required")
	}
	// reason is recorded in receipts/annotations (out of scope here); keep DB minimal.
	ct, err := m.pool.Exec(ctx, `
		UPDATE assets SET qc_status='rejected', qc_by=$2, qc_at=NOW()
		WHERE id=$1
	`, req.AssetId, strings.TrimSpace(req.RejectedBy))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reject: %v", err)
	}
	if ct.RowsAffected() == 0 {
		return nil, status.Error(codes.NotFound, "asset not found")
	}
	got, err := m.GetAsset(ctx, &metadatav1.GetAssetRequest{AssetId: req.AssetId})
	if err != nil {
		return nil, err
	}
	return &metadatav1.RejectAssetResponse{Asset: got.Asset}, nil
}

func (m *Metadata) BeginIngest(ctx context.Context, req *metadatav1.BeginIngestRequest) (*metadatav1.BeginIngestResponse, error) {
	if strings.TrimSpace(req.TaskId) == "" || strings.TrimSpace(req.AssetId) == "" {
		return nil, status.Error(codes.InvalidArgument, "task_id and asset_id required")
	}
	if _, err := uuid.Parse(req.AssetId); err != nil {
		return nil, status.Error(codes.InvalidArgument, "asset_id must be a UUID")
	}
	kind, err := ingestKindToDB(req.Kind)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var st string
	err = tx.QueryRow(ctx, `
		SELECT status FROM ingest_receipts
		WHERE task_id=$1 AND asset_id=$2 AND kind=$3
		FOR UPDATE
	`, req.TaskId, req.AssetId, kind).Scan(&st)
	if err != nil && err != pgx.ErrNoRows {
		return nil, status.Errorf(codes.Internal, "begin ingest: %v", err)
	}

	if err == nil && strings.ToLower(st) == "completed" {
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return &metadatav1.BeginIngestResponse{ShouldProcess: false, Status: "DUPLICATE"}, nil
	}

	if err == pgx.ErrNoRows {
		id := uuid.New().String()
		_, err = tx.Exec(ctx, `
			INSERT INTO ingest_receipts (id, task_id, asset_id, kind, status, created_at, updated_at)
			VALUES ($1,$2,$3,$4,'processing',NOW(),NOW())
		`, id, req.TaskId, req.AssetId, kind)
	} else {
		_, err = tx.Exec(ctx, `
			UPDATE ingest_receipts SET status='processing', updated_at=NOW(), error_message=NULL
			WHERE task_id=$1 AND asset_id=$2 AND kind=$3
		`, req.TaskId, req.AssetId, kind)
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "begin ingest write: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &metadatav1.BeginIngestResponse{ShouldProcess: true, Status: "OK"}, nil
}

func (m *Metadata) FinishIngest(ctx context.Context, req *metadatav1.FinishIngestRequest) (*metadatav1.FinishIngestResponse, error) {
	if strings.TrimSpace(req.TaskId) == "" || strings.TrimSpace(req.AssetId) == "" {
		return nil, status.Error(codes.InvalidArgument, "task_id and asset_id required")
	}
	if _, err := uuid.Parse(req.AssetId); err != nil {
		return nil, status.Error(codes.InvalidArgument, "asset_id must be a UUID")
	}
	kind, err := ingestKindToDB(req.Kind)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	newStatus := "failed"
	errMsg := strings.TrimSpace(req.ErrorMessage)
	if req.Success {
		newStatus = "completed"
		errMsg = ""
	}
	ct, err := m.pool.Exec(ctx, `
		UPDATE ingest_receipts
		SET status=$4, object_uri=$5, provenance_hash=$6, error_message=$7, updated_at=NOW()
		WHERE task_id=$1 AND asset_id=$2 AND kind=$3
	`, req.TaskId, req.AssetId, kind, newStatus, nullIfEmpty(req.ObjectUri), nullIfEmpty(req.ProvenanceHash), nullIfEmpty(errMsg))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "finish ingest: %v", err)
	}
	if ct.RowsAffected() == 0 {
		return nil, status.Error(codes.NotFound, "ingest receipt not found")
	}
	return &metadatav1.FinishIngestResponse{Status: "OK"}, nil
}

func (m *Metadata) UpsertMintRecord(ctx context.Context, req *metadatav1.UpsertMintRecordRequest) (*metadatav1.UpsertMintRecordResponse, error) {
	if req.Record == nil || strings.TrimSpace(req.Record.AssetId) == "" {
		return nil, status.Error(codes.InvalidArgument, "record.asset_id required")
	}
	if _, err := uuid.Parse(req.Record.AssetId); err != nil {
		return nil, status.Error(codes.InvalidArgument, "asset_id must be a UUID")
	}
	r := req.Record
	mintedAt := time.Now().UTC()
	if strings.TrimSpace(r.MintedAt) != "" {
		if t, err := time.Parse(time.RFC3339Nano, r.MintedAt); err == nil {
			mintedAt = t.UTC()
		} else if t, err := time.Parse(time.RFC3339, r.MintedAt); err == nil {
			mintedAt = t.UTC()
		}
	}
	_, err := m.pool.Exec(ctx, `
		INSERT INTO mint_records (asset_id, chain_id, contract, tx_hash, token_id, token_uri, provenance_cid, metadata_cid, minted_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (asset_id) DO UPDATE SET
			chain_id=EXCLUDED.chain_id,
			contract=EXCLUDED.contract,
			tx_hash=EXCLUDED.tx_hash,
			token_id=EXCLUDED.token_id,
			token_uri=EXCLUDED.token_uri,
			provenance_cid=EXCLUDED.provenance_cid,
			metadata_cid=EXCLUDED.metadata_cid,
			minted_at=EXCLUDED.minted_at
	`, r.AssetId, r.ChainId, r.Contract, r.TxHash, r.TokenId, r.TokenUri, r.ProvenanceCid, r.MetadataCid, mintedAt)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "upsert mint record: %v", err)
	}
	out := *r
	out.MintedAt = mintedAt.Format(time.RFC3339Nano)
	return &metadatav1.UpsertMintRecordResponse{Record: &out}, nil
}

func (m *Metadata) GetMintRecord(ctx context.Context, req *metadatav1.GetMintRecordRequest) (*metadatav1.GetMintRecordResponse, error) {
	if strings.TrimSpace(req.AssetId) == "" {
		return nil, status.Error(codes.InvalidArgument, "asset_id required")
	}
	row := m.pool.QueryRow(ctx, `
		SELECT asset_id, chain_id, contract, tx_hash, token_id, token_uri, provenance_cid, metadata_cid, minted_at
		FROM mint_records WHERE asset_id=$1
	`, req.AssetId)
	var assetID, contract, txHash, tokenID, tokenURI, provCID, metaCID string
	var chainID int32
	var mintedAt time.Time
	if err := row.Scan(&assetID, &chainID, &contract, &txHash, &tokenID, &tokenURI, &provCID, &metaCID, &mintedAt); err != nil {
		if err == pgx.ErrNoRows {
			return nil, status.Error(codes.NotFound, "mint record not found")
		}
		return nil, status.Errorf(codes.Internal, "get mint record: %v", err)
	}
	return &metadatav1.GetMintRecordResponse{
		Record: &metadatav1.MintRecord{
			AssetId:       assetID,
			ChainId:       chainID,
			Contract:      contract,
			TxHash:        txHash,
			TokenId:       tokenID,
			TokenUri:      tokenURI,
			ProvenanceCid: provCID,
			MetadataCid:   metaCID,
			MintedAt:      mintedAt.UTC().Format(time.RFC3339Nano),
		},
	}, nil
}
