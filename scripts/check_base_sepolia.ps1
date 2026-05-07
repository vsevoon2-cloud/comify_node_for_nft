[CmdletBinding()]
param(
  [string]$RpcUrl = "",
  [string]$Address = ""
)

$ErrorActionPreference = "Stop"

if (-not $RpcUrl) { $RpcUrl = $env:BASE_SEPOLIA_RPC_URL }
if (-not $RpcUrl) { throw "BASE_SEPOLIA_RPC_URL missing" }

function Rpc($method, $params) {
  $body = @{ jsonrpc = "2.0"; id = 1; method = $method; params = $params } | ConvertTo-Json -Depth 8
  Invoke-RestMethod -Method Post -Uri $RpcUrl -ContentType "application/json" -Body $body
}

$cid = (Rpc "eth_chainId" @()).result
Write-Host "[rpc] chainId=$cid (expect 0x14a34)"

if ($Address) {
  if ($Address -notmatch '^0x[0-9a-fA-F]{40}$') { throw "bad address: $Address" }
  $balHex = (Rpc "eth_getBalance" @($Address, "latest")).result
  $balWei = [System.Numerics.BigInteger]::Parse(($balHex -replace '^0x',''), [System.Globalization.NumberStyles]::AllowHexSpecifier)
  $balEth = [double]$balWei / 1e18
  Write-Host ("[rpc] balance({0})={1} ETH" -f $Address, $balEth)
}
