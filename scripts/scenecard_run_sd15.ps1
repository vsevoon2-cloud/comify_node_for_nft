$ErrorActionPreference = "Stop"

param(
  [Parameter(Mandatory = $true)][string]$ScreenshotPath,
  [Parameter(Mandatory = $true)][string]$SubtitleText,
  [string]$PositivePrompt = "oil painting, textured brushstrokes, cinematic still, dramatic lighting",
  [string]$NegativePrompt = "text, watermark, blurry, lowres",
  [string]$SceneMetaJson = "{}",
  [int]$Seed = 123,
  [int]$Steps = 20,
  [double]$CFG = 7.0,
  [int]$Width = 512,
  [int]$Height = 512,
  [string]$TaskId = ""
)

function Info($s) { Write-Host "[scenecard] $s" }

if (-not (Test-Path $ScreenshotPath)) {
  throw "ScreenshotPath not found: $ScreenshotPath"
}

$container = "change0-0-1-comfyui-1"
$dstName = "scenecard_input.png"
$dstPath = "/workspace/input/$dstName"

if (-not $TaskId) {
  $TaskId = "scenecard_" + (Get-Date -Format "yyyyMMdd_HHmmss")
}

Info "copy screenshot into ComfyUI volume: $dstPath"
docker exec $container bash -lc "mkdir -p /workspace/input" | Out-Null
docker cp $ScreenshotPath "${container}:${dstPath}" | Out-Null

$tmplPath = Join-Path (Resolve-Path (Join-Path $PSScriptRoot "..")).Path "comfyui/workflows/scenecard_v0_sd15_api_prompt.json"
$tmpl = Get-Content $tmplPath -Raw | ConvertFrom-Json

# Fill placeholders
$promptObj = $tmpl.prompt
$promptObj."11".inputs.text = $PositivePrompt
$promptObj."12".inputs.text = $NegativePrompt
$promptObj."13".inputs.image = $dstName

$promptObj."40".inputs.seed = $Seed
$promptObj."40".inputs.steps = $Steps
$promptObj."40".inputs.cfg = $CFG
$promptObj."40".inputs.prompt = $PositivePrompt
$promptObj."40".inputs.negative_prompt = $NegativePrompt

$promptObj."50".inputs.width = $Width
$promptObj."50".inputs.height = $Height

$promptObj."51".inputs.seed = $Seed
$promptObj."51".inputs.steps = $Steps
$promptObj."51".inputs.cfg = $CFG

$promptObj."60".inputs.subtitle_text = $SubtitleText
$promptObj."60".inputs.scene_meta_json = $SceneMetaJson

$promptObj."70".inputs.task_id = $TaskId
$promptObj."71".inputs.task_id = $TaskId

$body = @{ prompt = $promptObj } | ConvertTo-Json -Depth 20

Info "POST /prompt"
$resp = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:8188/prompt" -ContentType "application/json" -Body $body
$promptId = $resp.prompt_id
if (-not $promptId) { throw "no prompt_id in response" }
Info "prompt_id=$promptId"

Info "poll /history/$promptId"
$deadline = (Get-Date).AddMinutes(10)
while ($true) {
  if ((Get-Date) -gt $deadline) { throw "timeout waiting for prompt completion" }
  Start-Sleep -Seconds 2
  try {
    $hist = Invoke-RestMethod -Method Get -Uri ("http://127.0.0.1:8188/history/" + $promptId)
  } catch {
    continue
  }
  if ($hist.$promptId -and $hist.$promptId.outputs) {
    break
  }
}

# Try to find asset_id in node 70 outputs.
$assetId = $null
try {
  $node70 = $hist.$promptId.outputs."70"
  if ($node70 -and $node70.text -and $node70.text[0]) { $assetId = $node70.text[0] }
} catch {}

Info "done"
if ($assetId) {
  Info "asset_id=$assetId"
} else {
  Info "asset_id not found in history (check ComfyUI history UI); ingest should still have happened"
}
