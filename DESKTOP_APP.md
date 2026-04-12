# AINFT Desktop (Tauri) — deprecated developer client

**Status:** implemented but **deprecated** (`desktop/`)  
**Positioning (v3.2.1):** основной UI для тестов и работы разработчиков — **ComfyUI UI + AINFT ingest + CLI**. Десктоп не развивается и не обязателен.

The backend MVP (Compose, MinIO, PostgreSQL, tagging) is unchanged. This app is a **thin shell**: React UI → Tauri commands → **tonic** gRPC clients → existing services.

## What exists today

- Protos: `packages/contracts/proto/execution`, `metadata`
- Runtime defaults: execution-router `localhost:50051`, metadata `localhost:50052` (configurable in-app)

## What This App Still Does (Optional)

- `Generate` via `execution.v1.ExecutionRouter`
- `ListAssets` / `GetAsset`
- Preview image from `contentUri` (browser loads URL; ensure MinIO is reachable from the machine running the app)
- `AddTag` / `AddAnnotation` (manual)
- Auto tags shown when present on the asset (from tagging pipeline via metadata)
- Endpoint configuration + connection diagnostics

## Out of Scope

- Direct UI for `tagging-service`
- Image editing, streaming preview, WebSockets
- ComfyUI / self-hosted executor, ingest, approve/mint (use `ai-nft` CLI), auth

## Architecture

| Layer | Role |
|-------|------|
| React + TypeScript | UI only; **no gRPC from the browser** |
| Tauri (Rust) | gRPC via **tonic**, config file, DTOs with `serde` (`camelCase` JSON for the UI) |

Config file: OS app config dir, `desktop-config.json` (written when you click **Save endpoints**).

## Tauri commands

| Command | Purpose |
|---------|---------|
| `generate_asset` | `Generate` |
| `list_assets` | `ListAssets` |
| `get_asset` | `GetAsset` |
| `add_annotation` | `AddAnnotation` |
| `add_tag` | `AddTag` |
| `get_runtime_config` / `save_runtime_config` | Endpoint URLs |
| `check_backend_health` | TCP/gRPC reachability (connect + metadata `ListAssets` limit 1) |

## Run (development, optional)

1. Start backend: `docker compose -f docker-compose.mvp.yaml up` (or local services).
2. From repo root:
   - `cd desktop`
   - `npm install`
   - `npm run tauri dev`

Для основного dev-пути см. `MACOS_QUICKSTART.md` / `FLASH_DRIVE_DEPLOY.md` и запуск ComfyUI profile.

Rust builds protos via `tonic-build` + vendored `protoc` (`protoc-bin-vendored`). Icons: `python scripts/gen_icon.py` (optional; generates `icons/*.png` and `icon.ico`).

## Build (release)

```bash
cd desktop
npm install
npm run tauri build
```

- **Windows:** `.msi` / NSIS under `desktop/src-tauri/target/release/bundle/`
- **macOS:** run the same on a Mac to produce `.app` / `.dmg` (Apple code signing not configured here)

## Acceptance checks

- App starts on Windows and macOS
- Generate with `preferred_provider: echo` works without OpenRouter key
- New asset appears in list; detail shows image (if `contentUri` is reachable), tags, annotations
- Manual tag and annotation appear after refresh
- Backend errors surface in the UI without crashing the shell

## Future extension path

Richer product ideas (reactive canvas, ComfyUI streaming, inpainting, project files) belong in a **separate** roadmap and must not block this tester client.
