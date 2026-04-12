$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
$env:Path = "$env:USERPROFILE\go\bin;$env:Path"
New-Item -ItemType Directory -Force -Path packages/contracts/go/gen | Out-Null
python -m grpc_tools.protoc `
  -I packages/contracts/proto `
  --go_out=packages/contracts/go/gen --go_opt=paths=source_relative `
  --go-grpc_out=packages/contracts/go/gen --go-grpc_opt=paths=source_relative `
  packages/contracts/proto/execution/v1/execution.proto `
  packages/contracts/proto/metadata/v1/metadata.proto `
  packages/contracts/proto/tagging/v1/tagging.proto

New-Item -ItemType Directory -Force -Path services/tagging-service/tagging/v1 | Out-Null
python -m grpc_tools.protoc `
  -I packages/contracts/proto `
  --python_out=services/tagging-service `
  --grpc_python_out=services/tagging-service `
  packages/contracts/proto/tagging/v1/tagging.proto

Write-Host "proto codegen done"
