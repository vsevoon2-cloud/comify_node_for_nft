# Web3 (v3.2.1)

MVP цель: **proof-of-authorship** на Base Sepolia через ERC‑721 токен, в котором on-chain записаны:

- `assetId` (string) через `assetIdOf[tokenId]`
- `provenanceHash` (bytes32) через `provenanceHashOf[tokenId]`
- `tokenURI` указывает на `ipfs://<metadataCID>`

## Foundry project

Папка: `packages/web3/foundry`

Зависимости (локально, один раз):

```bash
cd packages/web3/foundry
forge --version
forge install foundry-rs/forge-std --no-commit
```

## Deploy (Base Sepolia)

Требуется:

- `BASE_SEPOLIA_RPC_URL`
- `OPERATOR_PRIVATE_KEY` (0x…)

```bash
cd packages/web3/foundry
export BASE_SEPOLIA_RPC_URL="https://..."
export OPERATOR_PRIVATE_KEY="0x..."

forge script script/Deploy.s.sol:Deploy \
  --rpc-url "$BASE_SEPOLIA_RPC_URL" \
  --private-key "$OPERATOR_PRIVATE_KEY" \
  --broadcast
```

Скопируй адрес контракта в `.env.local`/env:

```bash
AINFT_CONTRACT_ADDRESS=0x...
```

## Mint via CLI

См. `cmd/ai-nft`:

```bash
ai-nft approve <asset_id> --by dev@local
ai-nft mint <asset_id>
```

