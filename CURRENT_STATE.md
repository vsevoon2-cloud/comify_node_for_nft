# Current State

## Snapshot

- Дата: 2026-04-12
- Стадия: MVP backend реализован; v3.2.1 добавляет ComfyUI UI-first ingest + QC + mint контур
- Код: `services/` (Go), `services/tagging-service` (Python), `packages/contracts/`, `docker-compose.mvp.yaml`, `desktop/` (Tauri + React)

## What Is True Right Now

- Локальный MVP-стек поднимается через Compose; gRPC-контракты зафиксированы в `packages/contracts/proto`.
- ComfyUI доступен как профиль Compose (`--profile comfyui`) и становится основным UI для dev-тестов.
- Десктопное приложение в `desktop/` **deprecated** (v3.2.1), см. `DESKTOP_APP.md`.
- Документы до этого состояния были частично противоречивы: часть файлов описывала другой проект и другой стек.
- Источником текущего направления теперь считается `.cursor/plans/1-tech-spec.plan.md` вместе с обновлёнными проектными `.md`.

## Decisions Already Reflected

- Проект трактуется как `AI-NFT Factory`, а не как generic AI image backend.
- Базовая архитектурная идея: dual-execution (`self-hosted` + `API-driven` + `hybrid`).
- Ключевой инвариант: единый metadata pipeline независимо от execution backend.
- Mint и публикация рассматриваются как отдельный контур поверх canonical asset model.

## Open Decisions

- orchestration engine;
- service transport;
- основной backend stack;
- точный MVP scope;
- граница между publishing и mint;
- состав и формат внутренних контрактов.

## Immediate Next Step

Следующий корректный шаг — пройти end-to-end dev сценарий v3.2.1:

- ComfyUI UI генерирует ассет и через AINFT ingest фиксирует артефакты в MinIO/Postgres
- `ai-nft approve` переводит ассет в APPROVED
- `ai-nft mint` пинит в Pinata и минтит ERC-721 в Base Sepolia, пишет mint record в metadata

## Risks At Current Stage

- Начать писать код до фиксации orchestration и contracts.
- Смешать execution logic с metadata/business logic.
- Закрепить в документации несовместимые технологические решения.
