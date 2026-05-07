# Manual Testing (v3.2.1)

This document describes the **manual end-to-end test flow** for:

`ComfyUI UI → ingest → Postgres/MinIO → approve → mint (Base Sepolia)`.

## 0) Environment Files (Where Keys Live)

Repo root files:

- `.env.example` (template, committed)
- `.env` (local runtime, **gitignored**)
- `.env.bundle.example` (template for USB handoff, committed)
- `.env.bundle` (USB handoff with real keys, optional, not committed)

macOS one-click:

- `scripts/macos_oneclick.sh` creates `.env` from `.env.bundle` if present, else from `.env.example`.

## 1) Start Services

Windows (PowerShell):

```powershell
cd C:\NOSYS-WORK\change0-0-1
docker compose -f docker-compose.mvp.yaml up -d --build
docker compose -f docker-compose.mvp.yaml --profile comfyui up -d comfyui
```

Endpoints:

- ComfyUI UI: `http://localhost:8188`
- execution-router ingest: `http://localhost:8080/v1/ingest/comfyui`
- execution-router ComfyUI health: `http://localhost:8080/v1/comfyui/health`
- MinIO API: `http://localhost:9000` (Console: `http://localhost:9001`)
- metadata gRPC: `localhost:50052`

Quick health:

```powershell
curl -v --max-time 5 http://localhost:8080/v1/comfyui/health
```

Expected:

- `HTTP/1.1 200 OK` if ComfyUI is up
- `HTTP/1.1 503` if ComfyUI is down (expected in v3.2.1; no fallback)

## 1.1 ComfyUI Custom Nodes Auto-Install (MVP+)

ComfyUI container boot can auto-install/update custom nodes repos using `COMFYUI_CUSTOM_NODES`:

In `.env` (JSON array):

```env
COMFYUI_CUSTOM_NODES=[{"id":"comfyui-manager","url":"https://github.com/ltdrdata/ComfyUI-Manager","ref":"main","update":true}]
```

Then restart ComfyUI:

```powershell
docker compose -f docker-compose.mvp.yaml --profile comfyui up -d --build comfyui
docker compose -f docker-compose.mvp.yaml logs --tail 100 comfyui
```

You can also add a repo via CLI (writes into `.env`):

```powershell
.\.tools\bin\ai-nft.exe comfyui install https://github.com/user/nodes --id user-nodes --ref main --env .env
```

Reveal plan (deterministic zoom/crop from `provenance_hash`):

```powershell
curl -sS "http://localhost:8080/v1/reveal/plan?asset_id=ASSET_ID"
```

If image is not present in MinIO yet, provide dimensions:

```powershell
curl -sS "http://localhost:8080/v1/reveal/plan?asset_id=ASSET_ID&width=1024&height=1024"
```

## 2) Minimal Ingest Test (No UI)

This verifies ingest + provenance hash without generating an image.

```powershell
$prov = @{
  checkpoint = "test-checkpoint.safetensors"
  seed = 123
  steps = 20
  cfg = 7.0
  sampler = "euler"
  scheduler = "normal"
  prompt = "test prompt"
  negative_prompt = ""
  timestamp = (Get-Date).ToUniversalTime().ToString("o")
}

$body = @{
  task_id = "t1"
  asset_id = ""
  kind = "provenance"
  provenance = $prov
} | ConvertTo-Json -Depth 10

curl -sS -H "Content-Type: application/json" -d $body http://localhost:8080/v1/ingest/comfyui
```

Expected JSON:

- `asset_id` is returned (UUID)
- `provenance_hash` is returned (`0x` + 64 hex chars)

## 3) Minimal ComfyUI Workflow (Image → content_uri)

Goal: get an **Asset** with `content_uri` (PNG in MinIO).

Open ComfyUI: `http://localhost:8188`

Build a standard txt2img graph and add our node at the end:

1. `CheckpointLoaderSimple` (or equivalent)
2. `CLIP Text Encode (Prompt)` (positive)
3. `CLIP Text Encode (Negative Prompt)` (negative)
4. `Empty Latent Image`
5. `KSampler`
6. `VAE Decode` (output is `IMAGE`)
7. **`AI-NFT Ingest Image`** (category `AI_NFT`)
   - `task_id`: e.g. `dev-001`
   - `asset_id`: leave empty
   - `provenance_json`: paste JSON (example below)

Optional (recommended): also ingest provenance explicitly:

8. **`AI-NFT Ingest Provenance`**
   - `task_id`: same `dev-001`
   - `asset_id`: connect from output of `AI-NFT Ingest Image` (asset id)
   - `provenance_json`: same JSON

Example `provenance_json` (copy/paste):

```json
{
  "checkpoint": "sdxl_base_1.0.safetensors",
  "loras": [],
  "seed": 123,
  "steps": 25,
  "cfg": 7.0,
  "sampler": "euler",
  "scheduler": "normal",
  "prompt": "cyberpunk cat in neon city",
  "negative_prompt": "",
  "timestamp": "2026-04-12T01:20:00Z"
}
```

Expected:

- `AI-NFT Ingest Image` returns an `asset_id`
- metadata `Asset` gets `content_uri` and `provenance_hash`
- if you ran `AI-NFT Ingest Provenance`, `provenance_uri` is populated too

## 3.2 SceneCard (Subtitles + Scene Meta) via API (No Clicks)

This runs a full pipeline using ComfyUI API `POST /prompt` and our nodes:

- preprocess pose/canny/depth (for hashing + provenance)
- generate SD1.5 image (no ControlNet applied yet in this template)
- render subtitles bar
- ingest image + provenance

Prereqs:
- ComfyUI is up on `http://127.0.0.1:8188` (use `.\scripts\dev-up-comfyui-safe.ps1` if it dies on low RAM)

Run:

```powershell
.\scripts\scenecard_run_sd15.ps1 `
  -ScreenshotPath .\some\frame.png `
  -SubtitleText "— Короче, бабки к вторнику, блядь.`n— Ты охуел? Это нереально."
```

Optional scene meta:

```powershell
$meta = '{\"source_series\":\"Patriot\",\"season\":1,\"episode\":4,\"timestamp\":\"00:12:34\",\"artist_note\":\"pool guitar\"}'
.\scripts\scenecard_run_sd15.ps1 -ScreenshotPath .\some\frame.png -SubtitleText "..." -SceneMetaJson $meta
```

Expected:
- script prints `asset_id` (best-effort)
- `ai-nft list` shows a new asset with `provider=comfyui`, `content_uri`, `provenance_hash`, `provenance_uri`

### 3.1 ControlNet Provenance (MVP+)

If you use ControlNet inputs (pose/depth/canny), add their hashes into provenance to strengthen proof-of-authorship.

Suggested approach in ComfyUI:

- Use `AI-NFT Image SHA256 (PNG)` on the ControlNet input image output.
- Use `AI-NFT Provenance JSON` to build `provenance_json` including a `controlnet` array, e.g.:

```json
[
  {"model":"controlnet-openpose-sdxl.safetensors","weight":1.0,"input_image_sha256":"<sha256>"},
  {"model":"controlnet-depth-sdxl.safetensors","weight":0.8,"input_image_sha256":"<sha256>"}
]
```

Then pass that provenance into `AI-NFT Ingest Image/Provenance`.

## 4) Verify via gRPC (grpcurl)

See: `scripts/grpcurl-mvp-examples.ps1`

List:

```powershell
grpcurl -plaintext -d "{\"limit\":10}" localhost:50052 metadata.v1.MetadataService/ListAssets
```

Get asset:

```powershell
grpcurl -plaintext -d "{\"assetId\":\"ASSET_ID\"}" localhost:50052 metadata.v1.MetadataService/GetAsset
```

Approve:

```powershell
grpcurl -plaintext -d "{\"assetId\":\"ASSET_ID\",\"approvedBy\":\"dev@local\"}" localhost:50052 metadata.v1.MetadataService/ApproveAsset
```

## 5) Approve → Mint (Base Sepolia)

### 5.1 Deploy contract (Foundry)

See: `packages/web3/README.md`

You need:

- `BASE_SEPOLIA_RPC_URL`
- `OPERATOR_PRIVATE_KEY` (`0x...`)

After deploy, set:

- `AINFT_CONTRACT_ADDRESS=0x...`

### 5.2 Mint via CLI

CLI is built by `scripts/macos_oneclick.sh` to `./.tools/bin/ai-nft` on macOS.
On Windows, build it manually (Go 1.22+ required):

```powershell
go build -o .\.tools\bin\ai-nft.exe .\cmd\ai-nft
```

Mint requires env:

- `PINATA_JWT`
- `BASE_SEPOLIA_RPC_URL`
- `OPERATOR_PRIVATE_KEY`
- `AINFT_CONTRACT_ADDRESS`

Run:

```powershell
.\.tools\bin\ai-nft.exe approve ASSET_ID --by dev@local

# Optional stronger proof: commit-start anchor, then mintWithCommit.
.\.tools\bin\ai-nft.exe commit-start --commit 0x...
.\.tools\bin\ai-nft.exe mint ASSET_ID --commit 0x...
```

Expected:

- output contains `tx_hash`, `token_id`, `provenance_cid`, `metadata_cid`
- metadata `mint_record` exists (`GetMintRecord`)

## Notes

- `tagging-service` (Florence-2) may fail at runtime; generation/ingest should still work (auto-tags may be missing).
- Desktop app (`desktop/`) is **deprecated** in v3.2.1; primary UI is ComfyUI + ingest + CLI.
