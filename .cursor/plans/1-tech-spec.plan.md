---
name: AI-NFT Factory Technical Plan
overview: v3.2.1 source-of-truth. ComfyUI UI-first ingest + provenance hash + QC + Base Sepolia mint.
todos: []
isProject: false
---

# AI-NFT Factory

## Technical Plan v3.2.1 (Source of Truth)

- Дата: 2026-04-12
- Статус: Working Plan
- Изменения v3.2.1: ComfyUI UI-first ingest + provenance hash + QC approve/reject + Base Sepolia mint (ERC-721, proof-of-authorship)

## 1. Продуктовая цель (v3.2.1)

Дать разработчикам end-to-end контур:

`ComfyUI (UI) → ingest → canonical asset (Postgres/MinIO) → approve → mint (Base Sepolia)`.

## 2. Фиксированные решения

- UI по умолчанию: **ComfyUI** (порт `8188`) + кастомные ноды `AI_NFT/*`.
- Контур управления: **CLI** `cmd/ai-nft` (list/approve/mint).
- Orchestration engine: **не используется** (без Temporal; ручные CLI шаги).
- Vector DB: **не в MVP** (если понадобится лёгкий поиск: `pgvector` отдельной задачей).
- Web3:
  - chain: **Base Sepolia** (`chain_id=84532`)
  - standard: **ERC‑721**
  - “право” в MVP: **proof-of-authorship** (on-chain: `assetId` + `provenanceHash` + `tokenURI`)
  - IPFS pinning: **Pinata** (JWT)
- ComfyUI fallback: **нет**. Если comfyui недоступен: health-check/операции возвращают **503**.
- Desktop app: **deprecated** (остаётся в репо, но не основной UI).

## 3. Runtime компоненты (dev)

- `comfyui` (docker profile `comfyui`), UI `http://localhost:8188`
- `execution-router`:
  - gRPC `execution.v1.ExecutionRouter/Generate` (API-driven: openrouter/echo)
  - HTTP ingest: `POST /v1/ingest/comfyui` (ComfyUI → factory)
  - Health endpoint: `GET /v1/comfyui/health` (внутри делает `GET COMFYUI_BASE_URL/system_stats`)
- `metadata` (gRPC) + Postgres:
  - canonical `Asset`
  - QC state (`qc_status`)
  - ingest receipts (идемпотентность)
  - mint records
- MinIO: бинарные артефакты (png/pt/provenance.json)

## 4. Ingest contract (HTTP)

Endpoint: `POST /v1/ingest/comfyui`

Поддерживаемые content-types:

- `application/json` (local compose mode, file refs в shared volume)
- `multipart/form-data` (remote mode, файлы передаются байтами)

Обязательные поля:

- `task_id: string`
- `asset_id: string` (может быть пустым; тогда сервер генерирует UUID и возвращает в ответе)
- `kind: image|final_latent|step_latent|provenance`
- `provenance: object` (минимум: checkpoint, seed, steps, cfg, sampler, scheduler, prompt, negative_prompt, timestamp)

Идемпотентность:

- ключ: `(task_id, asset_id, kind)`
- семантика: повторный ingest возвращает `status=DUPLICATE` и не дублирует объект

Ответ:

```json
{"asset_id":"...","task_id":"...","status":"OK|DUPLICATE","content_uri":"...","provenance_hash":"0x..."}
```

## 5. Provenance hash

Считается в `execution-router`:

- canonical bytes: детерминированная JSON сериализация provenance объекта (sorted keys + stable number tokens, MVP)
- hash: `keccak256(canonical_bytes)`
- формат: `0x` + hex (32 bytes)

## 6. Metadata (gRPC + Postgres) изменения

`Asset` расширяется:

- `qc_status: PENDING|APPROVED|REJECTED`
- `provenance_hash`, `provenance_uri`
- `final_latent_uri`, `step_latents_prefix_uri`
- `workflow_uri` (опционально, MVP+)

Новые RPC:

- `UpsertAsset`
- `ApproveAsset` / `RejectAsset`
- `BeginIngest` / `FinishIngest` (идемпотентность)
- `UpsertMintRecord` / `GetMintRecord`

DB:

- `assets`: новые колонки под qc/provenance/latents
- `ingest_receipts`: unique `(task_id, asset_id, kind)`
- `mint_records`: 1 запись на asset (MVP)

## 7. Web3 mint (CLI)

CLI `ai-nft mint <asset_id>`:

1. Проверяет `qc_status=APPROVED`
2. Скачивает `content_uri` и `provenance_uri`
3. Pinata:
   - pinFile(image) → `imageCID`
   - pinJSON(provenance) → `provenanceCID`
   - pinJSON(token metadata) → `metadataCID`
4. Mint в Base Sepolia ERC‑721:
   - `mint(to, assetId, provenanceHash, tokenURI=ipfs://metadataCID)`
5. Пишет `MintRecord` в metadata

## 8. Dev acceptance

- `docker compose -f docker-compose.mvp.yaml --profile comfyui up -d` поднимает ComfyUI UI на `http://localhost:8188`.
- В ComfyUI workflow с `AI-NFT Ingest *` нодами:
  - после запуска графа появляется `Asset` в `ListAssets`,
  - `content_uri` открывается,
  - `provenance_hash` заполнен,
  - `final_latent_uri` и `step_latents_prefix_uri` заполнены при ingest латентов.
- `ai-nft approve <asset_id> --by dev@local` переводит ассет в APPROVED.
- `ai-nft mint <asset_id>` пинит в Pinata, минтит ERC‑721 в Base Sepolia и пишет mint record.

## 8.1 Deterministic Reveal Markup (Confirmations-based, v3.2.1)

Цель: **не менять финальное изображение**, а хранить детерминированную "разметку проявления" (zoom/crop plan),
которая зависит только от `provenance_hash` и может использоваться UI/клиентом при отображении по мере подтверждений транзакции.

Фиксируем:

- confirmations thresholds: **`[1, 25, 60, 90]`**
- зум всегда в **одну и ту же фокус-точку** (focal point) для конкретного ассета
- reveal план **не входит** в `provenance.json`, который хэшируется в `provenance_hash` (чтобы не было циклов)
- reveal план публикуется в token metadata JSON (IPFS) как воспроизводимая спецификация

Алгоритм (ainft_reveal_v1):

- seed: `provenance_hash`
- focal point: детерминированно из seed (например, через keccak-derived u/v в [0..1])
- для каждой стадии задаётся `visible_fraction` (доля видимой площади финального кадра), монотонно уменьшается с ростом confirmations
- crop box вычисляется из (W,H,focal point, visible_fraction)

Default `visible_fraction` schedule (можно изменить на уровне коллекции позже):

- 1 conf: `1.00` (видно почти всё)
- 25 conf: `0.70`
- 60 conf: `0.35`
- 90 conf: `0.15` (почти вплотную к фокус-точке, “дверь” в примере)

Source of truth для конфигурации reveal (MVP+):

- `modules.yaml` / `MODULES.md`

## 9. Поддержка экосистемы ComfyUI (MVP+)

Этот раздел фиксирует требования для дальнейшего расширения без ломки v3.2.1.

### 9.1 ControlNet stack (multi-control)

Требование: в одном запросе/recipe поддержать массив ControlNet-подключений:

- разные ControlNet модели
- разные входные изображения (pose/depth/canny и т.д.)
- разные веса/strength per control

### 9.2 Integrations: ComfyUI Manager via CLI

Интеграция через CLI:

- `ainft comfyui install <repo_url>` (пример: `ainft comfyui install https://github.com/user/nodes`)
  - установка кастомных нод репозитория в `custom_nodes/`
- при старте контейнера: проверка/обновление репозиториев (аналогично `cm-cli update`)
  - реализовано через `COMFYUI_CUSTOM_NODES` и boot-скрипт `comfyui/ainft_boot.sh`

### 9.3 Docker bootstrapping

Переменные окружения / политика старта:

- `COMFYUI_CUSTOM_NODES` — JSON-список репозиториев для автоустановки/обновления при старте
- volume-папки для моделей:
  - `/models/controlnet` — предзагрузка ControlNet моделей (`.safetensors`, etc.)

Source of truth for these presets (MVP+):

- `modules.yaml` (repo root), documented in `MODULES.md`

### 9.4 Provenance для ControlNet

Если в workflow использован ControlNet, в `provenance.json` должны быть записаны:

- имя/идентификатор ControlNet модели (и желательно хеш файла модели)
- параметры (strength/weight, start/end step если применимо)
- **хеш входного control-изображения** (pose/depth/etc.), чтобы доказуемо фиксировать источники композиции

Это усиливает proof-of-authorship при публикации/mint.
