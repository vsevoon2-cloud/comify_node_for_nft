param(
  [string]$ManifestPath = "MATERIAL LOAD/card-scraper/train_manifest.json",
  [switch]$DryRun
)

$ErrorActionPreference = "Stop"

if (!(Test-Path -LiteralPath $ManifestPath)) {
  throw "manifest not found: $ManifestPath"
}

$m = Get-Content -LiteralPath $ManifestPath -Raw | ConvertFrom-Json
if (!$m.dataset_out_dir) { throw "manifest missing dataset_out_dir" }
if (!$m.items) { throw "manifest missing items[]" }

$outDir = Join-Path (Get-Location) ($m.dataset_out_dir -replace '/', '\')
if (!$DryRun) {
  New-Item -Force -ItemType Directory -Path $outDir | Out-Null
}

foreach ($it in $m.items) {
  $rel = ($it.file -replace '/', '\')
  $src = Join-Path (Get-Location) $rel
  if (!(Test-Path -LiteralPath $src)) {
    Write-Warning "skip missing: $($it.file)"
    continue
  }

  $name = Split-Path -Leaf $src
  $dst = Join-Path $outDir $name
  $cap = [string]$it.caption
  $capPath = [IO.Path]::ChangeExtension($dst, ".txt")

  if ($DryRun) {
    Write-Host "[dry] copy $src -> $dst"
    Write-Host "[dry] write $capPath"
    continue
  }

  Copy-Item -LiteralPath $src -Destination $dst -Force
  Set-Content -LiteralPath $capPath -Value $cap -Encoding UTF8
}

Write-Host "OK: dataset prepared at $outDir"

