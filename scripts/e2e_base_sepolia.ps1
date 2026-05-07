$ErrorActionPreference = "Stop"

Set-Location (Resolve-Path (Join-Path $PSScriptRoot "..")).Path  # repo root

function Require-Env($name) {
  $v = [Environment]::GetEnvironmentVariable($name)
  if (-not $v) { $v = (Get-Item -Path "Env:$name" -ErrorAction SilentlyContinue).Value }
  if (-not $v) { throw "Missing env: $name" }
  return $v
}

Write-Host "== Loading .env into process =="
& "$PSScriptRoot\\env-load.ps1" -EnvPath ".env" | Out-Null

Write-Host "== Checking required env =="
Require-Env PINATA_JWT | Out-Null
Require-Env BASE_SEPOLIA_RPC_URL | Out-Null
Require-Env OPERATOR_PRIVATE_KEY | Out-Null
Require-Env AINFT_CONTRACT_ADDRESS | Out-Null  # set after deploy

Write-Host "== Building CLI (ai-nft) =="
if (!(Test-Path .tools/bin)) { New-Item -ItemType Directory -Force -Path .tools/bin | Out-Null }
& "C:\\Program Files\\Go\\bin\\go.exe" build -o .tools/bin/ai-nft.exe ./cmd/ai-nft

Write-Host "== Sanity: backend reachable =="
curl -sS http://localhost:8080/v1/comfyui/health | Out-Null

Write-Host "== Sanity: RPC chain id =="
& "$PSScriptRoot\\check_base_sepolia.ps1" -RpcUrl $env:BASE_SEPOLIA_RPC_URL | Out-Null

Write-Host ""
Write-Host "Usage:"
Write-Host "  1) Generate/ingest an asset via API (SceneCard):"
Write-Host "     .\\scripts\\scenecard_run_sd15.ps1 -ScreenshotPath .\\path\\frame.png -SubtitleText \"...\""
Write-Host "  2) Approve and mint (optionally with commit-start):"
Write-Host "     .\\.tools\\bin\\ai-nft.exe approve <asset_id> --by dev@local"
Write-Host "     .\\.tools\\bin\\ai-nft.exe commit-start --commit 0x..."
Write-Host "     .\\.tools\\bin\\ai-nft.exe mint <asset_id> --to 0x... --commit 0x..."
