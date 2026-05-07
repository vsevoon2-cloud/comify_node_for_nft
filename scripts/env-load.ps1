[CmdletBinding()]
param(
  [string]$EnvPath = ".env"
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path $EnvPath)) {
  throw "env file not found: $EnvPath"
}

Get-Content $EnvPath | ForEach-Object {
  $ln = $_
  if ($ln -match '^\s*#' -or $ln -match '^\s*$') { return }
  $k, $v = $ln -split '=', 2
  if (-not $k) { return }
  if ($null -eq $v) { $v = "" }
  [Environment]::SetEnvironmentVariable($k.Trim(), $v.Trim(), 'Process')
}

Write-Host "[env] loaded $EnvPath into Process env"
