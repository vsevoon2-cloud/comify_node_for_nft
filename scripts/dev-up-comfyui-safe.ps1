$ErrorActionPreference = "Stop"

$root = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
Set-Location $root

docker compose -f docker-compose.mvp.yaml -f docker-compose.comfyui.safe.yaml --profile comfyui up -d comfyui --force-recreate
docker ps --format "table {{.Names}}`t{{.Status}}`t{{.Ports}}" | findstr comfyui
