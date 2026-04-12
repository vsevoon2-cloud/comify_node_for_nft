# macOS Quickstart

This guide starts the backend MVP quickly on macOS.
For full "USB handoff + one command install" flow, see [FLASH_DRIVE_DEPLOY.md](/c:/NOSYS-WORK/change0-0-1/FLASH_DRIVE_DEPLOY.md).

## Prerequisites

- Docker Desktop (running)
- Node.js 20+
- npm 10+

## 1) Prepare environment

```bash
cd /path/to/change0-0-1
cp .env.example .env
```

`OPENROUTER_API_KEY` is optional if you use `preferred_provider=echo`.

## 2) Start backend (core MVP)

```bash
bash scripts/dev-up.sh
```

Core services started:

- `execution-router` : `localhost:50051`
- `metadata` : `localhost:50052`
- `tagging` : `localhost:50053`
- `minio` : `localhost:9000` (`console:9001`)
- `postgres` : `localhost:5432`

## 3) Verify health

```bash
bash scripts/dev-check.sh
```

## 4) Run desktop client

Desktop app is **deprecated** in v3.2.1. Primary dev loop is **ComfyUI UI + ingest + CLI**.

If you still need it:

```bash
cd desktop
npm install
npm run tauri dev
```

## 5) Stop everything

```bash
cd ..
bash scripts/dev-down.sh
```

## ComfyUI note

The `comfyui` service in `docker-compose.mvp.yaml` is configured for NVIDIA GPU passthrough.
On typical macOS hosts it is not the default path and may fail or run very slowly.
Use core MVP services first.

For v3.2.1 UI-first testing on macOS, prefer **remote ComfyUI** (GPU host) and point its `COMFYUI_INGEST_URL`
to your running `execution-router` HTTP (`http://<host>:8080/v1/ingest/comfyui`).
