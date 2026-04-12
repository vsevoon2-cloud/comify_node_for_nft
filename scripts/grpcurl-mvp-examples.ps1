# Requires grpcurl on PATH. Uses plaintext to local ports after `docker compose -f docker-compose.mvp.yaml up`.
# Replace ASSET_ID after a successful Generate.

Write-Host "Generate (echo provider, no OpenRouter key required):"
Write-Host 'grpcurl -plaintext -d "{\"prompt\":\"a red circle\",\"mode\":\"GENERATE_MODE_AUTO\",\"preferredProvider\":\"echo\"}" localhost:50051 execution.v1.ExecutionRouter/Generate'

Write-Host "`nGetAsset (camelCase JSON per proto):"
Write-Host 'grpcurl -plaintext -d "{\"assetId\":\"ASSET_ID\"}" localhost:50052 metadata.v1.MetadataService/GetAsset'

Write-Host "`nListAssets:"
Write-Host 'grpcurl -plaintext -d "{\"limit\":10}" localhost:50052 metadata.v1.MetadataService/ListAssets'

Write-Host "`nAddAnnotation:"
Write-Host 'grpcurl -plaintext -d "{\"assetId\":\"ASSET_ID\",\"type\":\"note\",\"text\":\"hello\",\"createdBy\":\"dev\"}" localhost:50052 metadata.v1.MetadataService/AddAnnotation'

Write-Host "`nApproveAsset (v3.2.1):"
Write-Host 'grpcurl -plaintext -d "{\"assetId\":\"ASSET_ID\",\"approvedBy\":\"dev@local\"}" localhost:50052 metadata.v1.MetadataService/ApproveAsset'
