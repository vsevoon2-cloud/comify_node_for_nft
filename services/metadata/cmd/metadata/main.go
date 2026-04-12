package main

import (
	"context"
	"log"
	"net"
	"os"
	"time"

	metadatav1 "ainft.local/contracts/gen/metadata/v1"
	"ainft.local/metadata/internal/server"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://ainft:ainft@localhost:5432/ainft?sslmode=disable"
	}
	addr := os.Getenv("GRPC_LISTEN")
	if addr == "" {
		addr = ":50052"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()

	if err := server.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	s := grpc.NewServer()
	svc := server.NewMetadata(pool)
	metadatav1.RegisterMetadataServiceServer(s, svc)
	reflection.Register(s)

	log.Printf("metadata gRPC listening on %s", addr)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
