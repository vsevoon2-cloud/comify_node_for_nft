$ErrorActionPreference = "Stop"

Set-Location (Split-Path $PSScriptRoot)  # repo root

function Require-Env($name) {
  $v = [Environment]::GetEnvironmentVariable($name)
  if (-not $v) { $v = (Get-Item -Path "Env:$name" -ErrorAction SilentlyContinue).Value }
  if (-not $v) { throw "Missing env: $name" }
  return $v
}

Write-Host "== Checking required env =="
Require-Env PINATA_JWT | Out-Null
Require-Env BASE_SEPOLIA_RPC_URL | Out-Null
Require-Env OPERATOR_PRIVATE_KEY | Out-Null
Require-Env AINFT_CONTRACT_ADDRESS | Out-Null

Write-Host "== Building CLI (ai-nft) =="
if (!(Test-Path .tools/bin)) { New-Item -ItemType Directory -Force -Path .tools/bin | Out-Null }
go build -o .tools/bin/ai-nft.exe ./cmd/ai-nft

Write-Host "== Sanity: backend reachable =="
curl -sS http://localhost:8080/v1/comfyui/health | Out-Null

Write-Host ""
Write-Host "Usage:"
Write-Host "  1) Generate/ingest an asset via ComfyUI UI (see MANUAL_TESTING.md)"
Write-Host "  2) Approve and mint:"
Write-Host "     .\\.tools\\bin\\ai-nft.exe approve <asset_id> --by dev@local"
Write-Host "     .\\.tools\\bin\\ai-nft.exe mint <asset_id>"

