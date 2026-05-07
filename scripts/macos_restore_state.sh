#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

COMPOSE_FILE="${COMPOSE_FILE:-docker-compose.mvp.yaml}"
BACKUP_DIR="${BACKUP_DIR:-backup}"
WITH_COMFYUI="${WITH_COMFYUI:-0}" # set 1 to also start comfyui profile

if [[ ! -f "$COMPOSE_FILE" ]]; then
  echo "[restore] compose file not found: $COMPOSE_FILE" >&2
  exit 1
fi
if [[ ! -d "$BACKUP_DIR" ]]; then
  echo "[restore] backup dir not found: $BACKUP_DIR" >&2
  exit 1
fi

project="$(basename "$ROOT_DIR")"
echo "[restore] root=$ROOT_DIR project=$project"

echo "[restore] start postgres + minio"
docker compose -f "$COMPOSE_FILE" up -d postgres minio

echo "[restore] restore postgres from $BACKUP_DIR/ainft.sql"
if [[ -f "$BACKUP_DIR/ainft.sql" ]]; then
  docker compose -f "$COMPOSE_FILE" exec -T postgres psql -U ainft -d ainft < "$BACKUP_DIR/ainft.sql"
else
  echo "[restore] WARN: $BACKUP_DIR/ainft.sql not found, skipping postgres restore"
fi

echo "[restore] restore minio data into container"
minio_id="$(docker compose -f "$COMPOSE_FILE" ps -q minio | head -n1)"
if [[ -n "$minio_id" && -d "$BACKUP_DIR/minio-data" ]]; then
  docker compose -f "$COMPOSE_FILE" stop minio
  docker cp "$BACKUP_DIR/minio-data/." "$minio_id:/data"
  docker compose -f "$COMPOSE_FILE" start minio
else
  echo "[restore] WARN: minio container or backup/minio-data not found, skipping"
fi

find_vol() {
  local exact="$1"
  local suffix="$2"
  if docker volume ls -q | grep -qx "$exact"; then
    echo "$exact"
    return 0
  fi
  docker volume ls -q | grep -E "${suffix}\$" | head -n1 || true
}

vol_comfy="$(find_vol "${project}_comfyui-data" "_comfyui-data")"
vol_hf="$(find_vol "${project}_hf-cache" "_hf-cache")"

if [[ -n "$vol_comfy" && -f "$BACKUP_DIR/comfyui-data.tgz" ]]; then
  echo "[restore] restore volume $vol_comfy from $BACKUP_DIR/comfyui-data.tgz"
  docker run --rm -v "${vol_comfy}:/v" -v "$ROOT_DIR/$BACKUP_DIR:/b" alpine sh -lc "cd /v && tar -xzf /b/comfyui-data.tgz"
else
  echo "[restore] INFO: comfyui-data.tgz or volume missing, skipping"
fi

if [[ -n "$vol_hf" && -f "$BACKUP_DIR/hf-cache.tgz" ]]; then
  echo "[restore] restore volume $vol_hf from $BACKUP_DIR/hf-cache.tgz"
  docker run --rm -v "${vol_hf}:/v" -v "$ROOT_DIR/$BACKUP_DIR:/b" alpine sh -lc "cd /v && tar -xzf /b/hf-cache.tgz"
else
  echo "[restore] INFO: hf-cache.tgz or volume missing, skipping"
fi

echo "[restore] start full stack"
docker compose -f "$COMPOSE_FILE" up -d

if [[ "$WITH_COMFYUI" == "1" ]]; then
  echo "[restore] start comfyui profile"
  docker compose -f "$COMPOSE_FILE" --profile comfyui up -d comfyui
fi

echo "[restore] done"

