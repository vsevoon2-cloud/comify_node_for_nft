#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

# Runtime knobs (override via env before running script)
#   DESKTOP_MODE: dev | build | none  (default: none; desktop is deprecated in v3.2.1)
#   COMFYUI_MODE: off | nvidia        (default: off on macOS)
#   OPEN_DOCKER_APP: 1 | 0            (default: 1)
DESKTOP_MODE="${DESKTOP_MODE:-none}"
COMFYUI_MODE="${COMFYUI_MODE:-off}"
OPEN_DOCKER_APP="${OPEN_DOCKER_APP:-1}"

log() { printf "\n[%s] %s\n" "$(date +%H:%M:%S)" "$*"; }
fail() { echo "ERROR: $*" >&2; exit 1; }

require_macos() {
  [[ "$(uname -s)" == "Darwin" ]] || fail "This script is for macOS only."
}

ensure_xcode_cli() {
  if xcode-select -p >/dev/null 2>&1; then
    return
  fi
  log "Installing Xcode Command Line Tools (one-time)."
  xcode-select --install || true
  fail "Xcode Command Line Tools installation was started. Re-run after it completes."
}

ensure_homebrew() {
  if command -v brew >/dev/null 2>&1; then
    return
  fi
  log "Installing Homebrew."
  /bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
}

activate_brew_shellenv() {
  if [[ -x /opt/homebrew/bin/brew ]]; then
    eval "$(/opt/homebrew/bin/brew shellenv)"
  elif [[ -x /usr/local/bin/brew ]]; then
    eval "$(/usr/local/bin/brew shellenv)"
  fi
}

brew_install_if_missing() {
  local pkg="$1"
  if brew list "$pkg" >/dev/null 2>&1; then
    return
  fi
  log "Installing brew package: $pkg"
  brew install "$pkg"
}

brew_install_cask_if_missing() {
  local cask="$1"
  if brew list --cask "$cask" >/dev/null 2>&1; then
    return
  fi
  log "Installing brew cask: $cask"
  brew install --cask "$cask"
}

ensure_core_tooling() {
  brew_install_if_missing node
  brew_install_if_missing rustup-init
  brew_install_if_missing go
  if ! command -v cargo >/dev/null 2>&1; then
    log "Initializing rustup."
    rustup-init -y --profile minimal
  fi
  if [[ -f "$HOME/.cargo/env" ]]; then
    # shellcheck disable=SC1090
    source "$HOME/.cargo/env"
  fi
}

ensure_docker_desktop() {
  brew_install_cask_if_missing docker
  if [[ "$OPEN_DOCKER_APP" == "1" ]]; then
    log "Ensuring Docker Desktop app is running."
    open -a Docker || true
  fi

  log "Waiting for Docker daemon."
  local n=0
  until docker info >/dev/null 2>&1; do
    n=$((n + 1))
    if (( n > 120 )); then
      fail "Docker daemon not ready. Open Docker Desktop and re-run."
    fi
    sleep 2
  done
}

ensure_env_file() {
  if [[ -f .env ]]; then
    log "Using existing .env"
    return
  fi
  if [[ -f .env.bundle ]]; then
    cp .env.bundle .env
    log "Created .env from .env.bundle"
    return
  fi
  cp .env.example .env
  log "Created .env from .env.example (fill OPENROUTER_API_KEY if needed)"
}

start_backend_core() {
  log "Starting core backend services."
  docker compose -f docker-compose.mvp.yaml up -d postgres minio metadata tagging execution-router
}

build_cli() {
  log "Building CLI (ai-nft)."
  mkdir -p .tools/bin
  (cd "$ROOT_DIR" && go build -o .tools/bin/ai-nft ./cmd/ai-nft)
  log "CLI built: $ROOT_DIR/.tools/bin/ai-nft"
}

start_comfyui_if_requested() {
  if [[ "$COMFYUI_MODE" == "off" ]]; then
    log "ComfyUI disabled (COMFYUI_MODE=off)."
    return
  fi

  if [[ "$COMFYUI_MODE" != "nvidia" ]]; then
    fail "Unknown COMFYUI_MODE='$COMFYUI_MODE' (allowed: off, nvidia)."
  fi

  log "Testing NVIDIA passthrough for ComfyUI."
  if ! docker run --rm --gpus all nvidia/cuda:12.3.2-base-ubuntu22.04 nvidia-smi >/dev/null 2>&1; then
    fail "NVIDIA passthrough is not available in Docker. Set COMFYUI_MODE=off for macOS default."
  fi

  log "Starting ComfyUI profile."
  docker compose -f docker-compose.mvp.yaml --profile comfyui up -d comfyui
}

setup_desktop() {
  if [[ "$DESKTOP_MODE" == "none" ]]; then
    log "Desktop step skipped (DESKTOP_MODE=none)."
    return
  fi

  log "Installing desktop npm dependencies."
  (cd desktop && npm install)

  if [[ "$DESKTOP_MODE" == "build" ]]; then
    log "Building desktop app bundle."
    (cd desktop && npm run tauri build)
    return
  fi

  if [[ "$DESKTOP_MODE" == "dev" ]]; then
    log "Launching desktop in dev mode."
    (cd desktop && npm run tauri dev)
    return
  fi

  fail "Unknown DESKTOP_MODE='$DESKTOP_MODE' (allowed: dev, build, none)."
}

print_summary() {
  echo
  echo "=== READY ==="
  echo "Backend:"
  docker compose -f docker-compose.mvp.yaml ps
  echo
  echo "MinIO API:     http://localhost:9000"
  echo "MinIO Console: http://localhost:9001"
  echo "gRPC execution: localhost:50051"
  echo "gRPC metadata:  localhost:50052"
  echo "gRPC tagging:   localhost:50053"
  echo "HTTP ingest:    http://localhost:8080/v1/ingest/comfyui"
  echo "Comfy health:   http://localhost:8080/v1/comfyui/health"
  if [[ "$COMFYUI_MODE" == "nvidia" ]]; then
    echo "ComfyUI UI:     http://localhost:8188"
  fi
  echo "COMFYUI_CUSTOM_NODES: set in .env to auto-install/update repos at ComfyUI boot"
  echo
  echo "CLI:"
  echo "  $ROOT_DIR/.tools/bin/ai-nft list"
}

main() {
  require_macos
  ensure_xcode_cli
  ensure_homebrew
  activate_brew_shellenv
  ensure_core_tooling
  ensure_docker_desktop
  ensure_env_file
  start_backend_core
  start_comfyui_if_requested
  build_cli
  print_summary
  setup_desktop
}

main "$@"
