package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	executionv1 "ainft.local/contracts/gen/execution/v1"
	metadatav1 "ainft.local/contracts/gen/metadata/v1"
	taggingv1 "ainft.local/contracts/gen/tagging/v1"
	"ainft.local/execution-router/internal/server"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
)

func main() {
	addr := os.Getenv("GRPC_LISTEN")
	if addr == "" {
		addr = ":50051"
	}
	metaAddr := os.Getenv("METADATA_ADDR")
	if metaAddr == "" {
		metaAddr = "localhost:50052"
	}
	tagAddr := os.Getenv("TAGGING_ADDR")
	if tagAddr == "" {
		tagAddr = "localhost:50053"
	}

	dialCtx, dialCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer dialCancel()
	metaConn, err := grpc.DialContext(dialCtx, metaAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("metadata dial: %v", err)
	}
	defer metaConn.Close()
	meta := metadatav1.NewMetadataServiceClient(metaConn)

	tagConn, err := grpc.DialContext(dialCtx, tagAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("tagging dial: %v", err)
	}
	defer tagConn.Close()
	tagger := taggingv1.NewTaggingServiceClient(tagConn)

	endpoint := os.Getenv("MINIO_ENDPOINT")
	if endpoint == "" {
		endpoint = "localhost:9000"
	}
	access := os.Getenv("MINIO_ACCESS_KEY")
	if access == "" {
		access = "minioadmin"
	}
	secret := os.Getenv("MINIO_SECRET_KEY")
	if secret == "" {
		secret = "minioadmin"
	}
	useSSL := os.Getenv("MINIO_USE_SSL") == "true"

	mc, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(access, secret, ""),
		Secure: useSSL,
	})
	if err != nil {
		log.Fatalf("minio: %v", err)
	}

	bucket := os.Getenv("MINIO_BUCKET")
	if bucket == "" {
		bucket = "assets"
	}
	publicBase := os.Getenv("MINIO_PUBLIC_BASE")
	if publicBase == "" {
		publicBase = "http://localhost:9000"
	}

	svc := server.NewRouter(server.Config{
		OpenRouterKey:   os.Getenv("OPENROUTER_API_KEY"),
		OpenRouterModel: os.Getenv("OPENROUTER_MODEL"),
		PublicBaseURL:   publicBase,
		Bucket:          bucket,
		Minio:           mc,
		Metadata:        meta,
		Tagger:          tagger,
	})

	bucketCtx, bucketCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer bucketCancel()
	if err := svc.EnsureBucket(bucketCtx); err != nil {
		log.Fatalf("bucket: %v", err)
	}

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	s := grpc.NewServer()
	executionv1.RegisterExecutionRouterServer(s, svc)
	reflection.Register(s)
	log.Printf("execution-router listening on %s", addr)

	httpAddr := os.Getenv("HTTP_LISTEN")
	if httpAddr == "" {
		httpAddr = ":8080"
	}
	go func() {
		hs := &http.Server{
			Addr:              httpAddr,
			Handler:           svc.HTTPHandler(),
			ReadHeaderTimeout: 5 * time.Second,
		}
		log.Printf("execution-router http listening on %s", httpAddr)
		if err := hs.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("http server error: %v", err)
		}
	}()

	if err := s.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
