# Flash Drive Deploy (macOS)

This is the single-file setup flow to run the project on another macOS machine.

## 1) Prepare package before copying to USB

From your current machine:

```bash
cd /path/to/change0-0-1
cp .env.bundle.example .env.bundle
```

Edit `.env.bundle` and put your API keys there.

If you want to ship live keys, keep `.env.bundle` in the copied folder.

### Optional: Ship Current State (DB + MinIO + ComfyUI volumes)

If you want the target machine to continue **from the exact current state** (assets/QC/mint records), create a stateful zip on Windows:

```powershell
cd C:\NOSYS-WORK\change0-0-1
.\scripts\windows_pack_with_state.ps1
```

This creates `..\change0-0-1-with-state.zip` and includes `backup/` with:
- `ainft.sql` (Postgres dump)
- `minio-data/` (MinIO objects)
- `comfyui-data.tgz` and `hf-cache.tgz` (named volumes)

## 2) On target macOS machine (one command)

```bash
cd /Volumes/<USB_NAME>/change0-0-1
bash scripts/macos_oneclick.sh
```

После этого CLI будет доступен как:

```bash
./.tools/bin/ai-nft list
```

What this script does:

- installs Xcode CLI tools check (prompts once if missing)
- installs Homebrew if missing
- installs Node + Rust toolchain
- installs and starts Docker Desktop
- creates `.env` from `.env.bundle` (or `.env.example`)
- starts backend services via Docker Compose
- builds CLI to `.tools/bin/ai-nft`
- optionally installs/runs deprecated Tauri desktop (see `DESKTOP_MODE`)
- v3.2.1 primary path: ComfyUI UI + ingest + `cmd/ai-nft` CLI

## 3) Keys and configuration

Main file: `.env` (auto-created from `.env.bundle`).

Variables:

- `OPENROUTER_API_KEY`, `OPENROUTER_MODEL` — optional (API-driven generate)
- `COMFYUI_INGEST_URL` — where ComfyUI custom nodes POST artifacts (default points to `execution-router:8080`)
- Web3 (only if you use `ai-nft mint`):
  - `PINATA_JWT`
  - `BASE_SEPOLIA_RPC_URL`
  - `OPERATOR_PRIVATE_KEY`
  - `AINFT_CONTRACT_ADDRESS`

If key is empty, use provider `echo` in desktop app.

## 4) How to override behavior

Use env vars when running `macos_oneclick.sh`:

```bash
DESKTOP_MODE=build bash scripts/macos_oneclick.sh
```

Available flags:

- `DESKTOP_MODE=dev|build|none`
- `COMFYUI_MODE=off|nvidia`
- `OPEN_DOCKER_APP=1|0`

Defaults on macOS:

- `DESKTOP_MODE=none` (desktop deprecated)
- `COMFYUI_MODE=off`
- `OPEN_DOCKER_APP=1`

## 5) ComfyUI / GPU

Current `comfyui` profile in `docker-compose.mvp.yaml` is NVIDIA passthrough mode.

On most macOS hosts:

- keep `COMFYUI_MODE=off`
- run only core MVP stack

Use `COMFYUI_MODE=nvidia` only if Docker NVIDIA passthrough is actually available.

## 6) Stop project

```bash
bash scripts/dev-down.sh
```

## 7) Restore Shipped State (macOS)

If you copied the **stateful zip** to the Mac, unzip it and run:

```bash
cd /path/to/change0-0-1
bash scripts/macos_restore_state.sh
```
