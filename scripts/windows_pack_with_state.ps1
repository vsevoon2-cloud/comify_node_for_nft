[CmdletBinding()]
param(
  [string]$ComposeFile = "docker-compose.mvp.yaml",
  [string]$BackupDir = "backup",
  [string]$OutZip = "..\\change0-0-1-with-state.zip",
  [bool]$StopBeforeZip = $true,
  [bool]$RestartAfter = $false
)

$ErrorActionPreference = "Stop"

function Info($s) { Write-Host "[pack] $s" }

$root = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
Set-Location $root

if (-not (Test-Path $ComposeFile)) {
  throw "compose file not found: $ComposeFile (cwd=$root)"
}

$project = Split-Path -Leaf $root

$backupPath = (Resolve-Path (Join-Path $root $BackupDir) -ErrorAction SilentlyContinue)
if (-not $backupPath) {
  New-Item -Force -ItemType Directory (Join-Path $root $BackupDir) | Out-Null
  $backupPath = Resolve-Path (Join-Path $root $BackupDir)
}
$backupPath = $backupPath.Path

Info "root=$root"
Info "project=$project"
Info "backup=$backupPath"

Info "discover containers via docker compose"
$pg = (docker compose -f $ComposeFile ps -q postgres) | Select-Object -First 1
$minio = (docker compose -f $ComposeFile ps -q minio) | Select-Object -First 1
$haveAny = (docker compose -f $ComposeFile ps -q) | Select-Object -First 1
if (-not $haveAny) {
  throw "no running containers for this compose project. Run: docker compose -f $ComposeFile up -d"
}
if (-not $pg) { throw "postgres container not found/running" }
if (-not $minio) { throw "minio container not found/running" }

Info "backup postgres -> $BackupDir\\ainft.sql"
docker exec $pg pg_dump -U ainft -d ainft | Out-File -FilePath (Join-Path $backupPath "ainft.sql") -Encoding utf8

Info "backup minio data -> $BackupDir\\minio-data\\"
$minioOut = Join-Path $backupPath "minio-data"
New-Item -Force -ItemType Directory $minioOut | Out-Null
docker cp "${minio}:/data/." $minioOut | Out-Null

function FindVolumeExactOrSuffix([string]$exact, [string]$suffix) {
  $vols = docker volume ls -q
  $v = $vols | Where-Object { $_ -eq $exact } | Select-Object -First 1
  if ($v) { return $v }
  return ($vols | Where-Object { $_ -like "*$suffix" } | Select-Object -First 1)
}

$volComfy = FindVolumeExactOrSuffix "${project}_comfyui-data" "_comfyui-data"
$volHF = FindVolumeExactOrSuffix "${project}_hf-cache" "_hf-cache"

Info "backup volumes via alpine tar (this may pull alpine image once)"
if ($volComfy) {
  Info "backup volume $volComfy -> $BackupDir\\comfyui-data.tgz"
  docker run --rm -v "${volComfy}:/v" -v "${backupPath}:/b" alpine sh -lc "cd /v && tar -czf /b/comfyui-data.tgz ." | Out-Null
} else {
  Info "WARN: comfyui-data volume not found, skipping"
}

if ($volHF) {
  Info "backup volume $volHF -> $BackupDir\\hf-cache.tgz"
  docker run --rm -v "${volHF}:/v" -v "${backupPath}:/b" alpine sh -lc "cd /v && tar -czf /b/hf-cache.tgz ." | Out-Null
} else {
  Info "WARN: hf-cache volume not found, skipping"
}

if ($StopBeforeZip) {
  Info "stopping containers (so nothing changes while zipping)"
  docker compose -f $ComposeFile --profile comfyui stop | Out-Null
}

$outAbs = (Resolve-Path (Join-Path $root $OutZip) -ErrorAction SilentlyContinue)
if ($outAbs) { $outAbs = $outAbs.Path } else { $outAbs = (Join-Path $root $OutZip) }

if (Test-Path $outAbs) {
  try {
    Remove-Item -Force $outAbs
  } catch {
    # If the existing zip is locked (Explorer/AV/indexer), fall back to a unique name.
    $dir = Split-Path -Parent $outAbs
    $base = [IO.Path]::GetFileNameWithoutExtension($outAbs)
    $outAbs = Join-Path $dir ("{0}-{1}.zip" -f $base, (Get-Date -Format "yyyyMMdd-HHmmss"))
    Info "WARN: existing zip locked, using new output: $outAbs"
  }
}

Info "zip project -> $outAbs"
Compress-Archive -Path (Join-Path $root "*") -DestinationPath $outAbs -Force

if ($RestartAfter) {
  Info "restarting containers"
  docker compose -f $ComposeFile up -d | Out-Null
}

Info "done"
