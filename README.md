# AI-NFT Factory (v3.2.1)

ComfyUI UI-first pipeline:

`ComfyUI (UI) → HTTP ingest → Postgres/MinIO → approve → mint (Base Sepolia ERC-721)`

Source of truth plan: `.cursor/plans/1-tech-spec.plan.md`.

## Clone From Git

```bash
git clone https://github.com/vsevoon2-cloud/change.git
cd change
```

Create local env (never commit real keys):

```bash
cp .env.example .env
```

Edit `.env` and set at least:

- `COMFYUI_INGEST_URL` (for ComfyUI nodes)
- (optional) `OPENROUTER_API_KEY` (API-driven generate mode)
- (only for mint) `PINATA_JWT`, `BASE_SEPOLIA_RPC_URL`, `OPERATOR_PRIVATE_KEY`, `AINFT_CONTRACT_ADDRESS`

## Quickstart (Windows)

Prereqs:
- Docker Desktop
- `curl`
- (Optional) Go 1.22+ to build CLI

Start core services:

```powershell
cd C:\NOSYS-WORK\change0-0-1
docker compose -f docker-compose.mvp.yaml up -d --build
```

Start ComfyUI:

```powershell
docker compose -f docker-compose.mvp.yaml --profile comfyui up -d --build comfyui
```

If ComfyUI dies while loading a checkpoint on a low-RAM host, start it in safe mode:

```powershell
.\scripts\dev-up-comfyui-safe.ps1
```

This uses `docker-compose.comfyui.safe.yaml` and starts ComfyUI with `--lowvram`.

Check:

```powershell
curl -v --max-time 5 http://localhost:8080/v1/comfyui/health
```

Open UI:
- ComfyUI: `http://localhost:8188`
- MinIO console: `http://localhost:9001`

## CLI (ai-nft)

Build (Windows):

```powershell
cd C:\NOSYS-WORK\change0-0-1
go build -o .\.tools\bin\ai-nft.exe .\cmd\ai-nft
.\.tools\bin\ai-nft.exe list
```

On macOS, `scripts/macos_oneclick.sh` builds it to `./.tools/bin/ai-nft`.

Commands:
- `ai-nft list`
- `ai-nft approve <asset_id> --by dev@local`
- `ai-nft mint <asset_id>` (requires Base Sepolia + Pinata env)
- `ai-nft comfyui install <repo_url> --env .env` (adds to `COMFYUI_CUSTOM_NODES`)

## ComfyUI Custom Nodes (AI_NFT)

Our custom nodes live in `comfyui/custom_nodes/ainft_saver` and are mounted into the ComfyUI container at:

- `/workspace/custom_nodes/ainft_saver`

Nodes:
- `AI-NFT Ingest Image`
- `AI-NFT Ingest Provenance`
- `AI-NFT Ingest Final Latent` / `Step Latent`
- `AI-NFT Image SHA256 (PNG)` (for ControlNet input provenance)
- `AI-NFT Provenance JSON` (helper to assemble provenance JSON)

## ComfyUI Manager / Auto-Install Custom Nodes (MVP+)

ComfyUI container boot runs `comfyui/ainft_boot.sh`:
- reads `COMFYUI_CUSTOM_NODES` (JSON array)
- clones/updates repos into `/workspace/custom_nodes/<id>`

Example `.env`:

```env
COMFYUI_CUSTOM_NODES=[{"id":"comfyui-manager","url":"https://github.com/ltdrdata/ComfyUI-Manager","ref":"main","update":true}]
```

Restart ComfyUI after changes:

```powershell
docker compose -f docker-compose.mvp.yaml --profile comfyui up -d --build comfyui
docker compose -f docker-compose.mvp.yaml logs --tail 100 comfyui
```

## Manual Testing

See [MANUAL_TESTING.md](./MANUAL_TESTING.md).

## SceneCard v0 (No Clicks)

Run a full SceneCard pipeline via ComfyUI API (SD 1.5 + subtitles + ingest):

```powershell
.\scripts\scenecard_run_sd15.ps1 -ScreenshotPath .\path\to\frame.png -SubtitleText "..."
```
