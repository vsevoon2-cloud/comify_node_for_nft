#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

BUILD_FLAG=()
if [[ "${BUILD:-0}" == "1" ]]; then
  BUILD_FLAG+=(--build)
fi

docker compose -f docker-compose.mvp.yaml up -d "${BUILD_FLAG[@]}" postgres minio metadata tagging execution-router
docker compose -f docker-compose.mvp.yaml ps
