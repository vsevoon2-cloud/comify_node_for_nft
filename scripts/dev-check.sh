#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

echo "== docker compose ps =="
docker compose -f docker-compose.mvp.yaml ps

echo
echo "== HTTP checks =="
for url in \
  "http://localhost:9000/minio/health/live" \
  "http://localhost:9001" \
  "http://localhost:8080/v1/comfyui/health"
do
  code="$(curl -s -o /dev/null -w "%{http_code}" "$url" || true)"
  printf "%s -> %s\n" "$url" "$code"
done

echo
echo "== gRPC ports =="
for port in 50051 50052 50053; do
  if nc -z localhost "$port" >/dev/null 2>&1; then
    echo "localhost:$port -> open"
  else
    echo "localhost:$port -> closed"
  fi
done
