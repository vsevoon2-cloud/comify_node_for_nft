package server

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	executionv1 "ainft.local/contracts/gen/execution/v1"
	metadatav1 "ainft.local/contracts/gen/metadata/v1"
	taggingv1 "ainft.local/contracts/gen/tagging/v1"
	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Config struct {
	OpenRouterKey   string
	OpenRouterModel string
	PublicBaseURL   string
	Bucket          string
	Minio           *minio.Client
	Metadata        metadatav1.MetadataServiceClient
	Tagger          taggingv1.TaggingServiceClient
}

type Router struct {
	executionv1.UnimplementedExecutionRouterServer
	cfg Config
}

func NewRouter(cfg Config) *Router {
	if cfg.OpenRouterModel == "" {
		cfg.OpenRouterModel = "google/gemini-2.5-flash-image"
	}
	return &Router{cfg: cfg}
}

func (r *Router) EnsureBucket(ctx context.Context) error {
	exists, err := r.cfg.Minio.BucketExists(ctx, r.cfg.Bucket)
	if err != nil {
		return err
	}
	if !exists {
		return r.cfg.Minio.MakeBucket(ctx, r.cfg.Bucket, minio.MakeBucketOptions{})
	}
	return nil
}

func (r *Router) Generate(ctx context.Context, req *executionv1.GenerateRequest) (*executionv1.GenerateResponse, error) {
	if strings.TrimSpace(req.Prompt) == "" {
		return nil, status.Error(codes.InvalidArgument, "prompt required")
	}
	assetID := uuid.New().String()
	taskID := assetID

	mode := req.Mode
	if mode == executionv1.GenerateMode_GENERATE_MODE_UNSPECIFIED {
		mode = executionv1.GenerateMode_GENERATE_MODE_AUTO
	}

	pref := strings.ToLower(strings.TrimSpace(req.PreferredProvider))
	hasKey := strings.TrimSpace(r.cfg.OpenRouterKey) != ""

	if pref == "comfyui" {
		hctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if err := r.checkComfyUI(hctx); err != nil {
			return nil, status.Error(codes.Unavailable, err.Error())
		}
		return nil, status.Error(codes.Unimplemented, "comfyui execution via gRPC is not implemented in v3.2.1; use ComfyUI UI + AINFT ingest")
	}

	useEchoOnly, tryOpenRouter := decideRoute(pref, mode, hasKey)
	if useEchoOnly && !tryOpenRouter {
		return r.runEchoPipeline(ctx, req, assetID, taskID)
	}

	if tryOpenRouter {
		img, modelUsed, err := openRouterImage(ctx, r.cfg.OpenRouterKey, r.cfg.OpenRouterModel, req.Prompt, req.GetNegativePrompt())
		if err == nil {
			return r.runPipelineWithBytes(ctx, req, assetID, taskID, img, "openrouter", modelUsed, metadatav1.SourceType_SOURCE_TYPE_API)
		}
		log.Printf("openrouter failed: %v", err)
		if mode == executionv1.GenerateMode_GENERATE_MODE_API {
			return &executionv1.GenerateResponse{
				TaskId:        taskID,
				AssetId:       assetID,
				Status:        executionv1.GenerateStatus_GENERATE_STATUS_FAILED,
				ErrorMessage:  err.Error(),
				ProviderUsed:  "openrouter",
				ModelUsed:     r.cfg.OpenRouterModel,
			}, nil
		}
	}

	return r.runEchoPipeline(ctx, req, assetID, taskID)
}

func decideRoute(pref string, mode executionv1.GenerateMode, hasKey bool) (echoOnly bool, tryOpenRouter bool) {
	switch pref {
	case "echo":
		return true, false
	case "openrouter":
		if !hasKey {
			return true, false
		}
		return false, true
	default:
		if pref != "" {
			return true, false
		}
		if !hasKey {
			return true, false
		}
		return false, true
	}
}

func (r *Router) runEchoPipeline(ctx context.Context, req *executionv1.GenerateRequest, assetID, taskID string) (*executionv1.GenerateResponse, error) {
	img := echoPNG(req.Prompt)
	return r.runPipelineWithBytes(ctx, req, assetID, taskID, img, "echo", "echo-v1", metadatav1.SourceType_SOURCE_TYPE_MOCK)
}

func (r *Router) runPipelineWithBytes(ctx context.Context, req *executionv1.GenerateRequest, assetID, taskID string, png []byte, provider, modelUsed string, src metadatav1.SourceType) (*executionv1.GenerateResponse, error) {
	objectName := assetID + ".png"
	_, err := r.cfg.Minio.PutObject(ctx, r.cfg.Bucket, objectName, bytes.NewReader(png), int64(len(png)), minio.PutObjectOptions{ContentType: "image/png"})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "minio: %v", err)
	}

	base := strings.TrimRight(r.cfg.PublicBaseURL, "/")
	contentURI := fmt.Sprintf("%s/%s/%s", base, r.cfg.Bucket, objectName)

	taggingDisabled := strings.TrimSpace(os.Getenv("TAGGING_DISABLED")) == "1"
	tagCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	var tagResp *taggingv1.GenerateTagsResponse
	if taggingDisabled {
		tagResp = nil
	} else {
		tagResp, err = r.cfg.Tagger.GenerateTags(tagCtx, &taggingv1.GenerateTagsRequest{
			Source: &taggingv1.GenerateTagsRequest_ImageBytes{ImageBytes: png},
		})
	}
	var initial []*metadatav1.TagInput
	if err != nil {
		log.Printf("tagging failed (continuing without auto tags): %v", err)
	} else if tagResp != nil {
		for _, t := range tagResp.Tags {
			if t == nil || strings.TrimSpace(t.Value) == "" {
				continue
			}
			initial = append(initial, &metadatav1.TagInput{
				Value:      strings.TrimSpace(t.Value),
				Confidence: t.Confidence,
				Source:     metadatav1.TagSource_TAG_SOURCE_AUTO,
			})
		}
	}

	metaCtx, metaCancel := context.WithTimeout(ctx, 30*time.Second)
	defer metaCancel()

	_, err = r.cfg.Metadata.CreateAsset(metaCtx, &metadatav1.CreateAssetRequest{
		Asset: &metadatav1.Asset{
			Id:         assetID,
			Prompt:     req.Prompt,
			ContentUri: contentURI,
			SourceType: src,
			Provider:   provider,
			Model:      modelUsed,
			Status:     metadatav1.AssetStatus_ASSET_STATUS_COMPLETED,
			CreatedAt:  time.Now().UTC().Format(time.RFC3339Nano),
		},
		InitialTags: initial,
	})
	if err != nil {
		_ = r.cfg.Minio.RemoveObject(ctx, r.cfg.Bucket, objectName, minio.RemoveObjectOptions{})
		return nil, status.Errorf(codes.Internal, "metadata: %v", err)
	}

	return &executionv1.GenerateResponse{
		TaskId:       taskID,
		AssetId:      assetID,
		Status:       executionv1.GenerateStatus_GENERATE_STATUS_COMPLETED,
		ContentUri:   contentURI,
		ProviderUsed: provider,
		ModelUsed:    modelUsed,
	}, nil
}
