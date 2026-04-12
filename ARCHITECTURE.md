# Architecture

## System Intent

AI-NFT Factory — это платформа генерации, обработки, проверки и публикации визуальных артефактов, в которой execution infrastructure сменяема, а продуктовый и data pipeline едины.

Система должна поддерживать:

- `self-hosted` execution;
- `API-driven` execution;
- `hybrid` execution с маршрутизацией и fallback.

## Architectural Thesis

Система строится вокруг одного тезиса:

`execution backend` — это сменяемая инфраструктурная деталь, а не центр предметной модели.

Из этого следуют правила:

- пользовательский сценарий не зависит от типа backend;
- metadata формат не зависит от типа backend;
- mint/publish используют уже нормализованный asset;
- orchestration отделён от provider-specific реализации.

## Logical Layers

| Layer | Role |
|---|---|
| Presentation | user/operator/admin interfaces, external API |
| Orchestration | task lifecycle, workflow coordination, retries |
| Execution | self-hosted inference and external providers |
| Data | canonical asset storage, annotations, tags, signatures |
| Web3 | IPFS upload, metadata packaging, mint execution |

## Core Components

## 1. Gateway

Точка входа для клиентов и UI.

Ответственность:

- authentication/authorization;
- request validation;
- coarse-grained API для продуктовых сценариев;
- агрегация ответов из внутренних сервисов.

## 2. Orchestration

Координирует long-running flows.

Ответственность:

- создание и перевод `GenerationTask` по стадиям;
- запуск generation pipeline;
- retry/idempotency policy;
- coordination между execution, metadata, QC, publishing и mint.

## 3. Execution Router

Изолирует систему от деталей конкретных backends.

Ответственность:

- выбор backend по policy;
- health-aware routing;
- fallback/retry на уровне execution;
- normalization execution result;
- фиксация provenance: provider, model, mode, execution metadata.

v3.2.1 дополнения:

- HTTP ingest boundary для ComfyUI: `POST /v1/ingest/comfyui`
- Health-check ComfyUI: `GET /system_stats` (router использует для `GET /v1/comfyui/health`)
- Provenance hash считается в execution-router: `keccak256(canonical_provenance_json_bytes)`
  - canonicalization для MVP: детерминированная JSON сериализация (sorted keys + stable number tokens). Не заявляет полную RFC8785 совместимость для всех edge-cases IEEE754.

Не его зона ответственности:

- долговременное хранение asset;
- user/business permissions;
- QC decisions;
- mint business rules.

## 4. Metadata Service

Canonical owner доменных данных об asset.

Ответственность:

- `Asset` как главная сущность;
- `Tag`, `Annotation`, `Signature`;
- versioning and provenance;
- связи с collection, publication и mint state;
- query/read model для UI и операторов.

## 5. QC Layer

Валидация качества и пригодности контента.

Возможные функции:

- automatic scoring;
- rule-based filtering;
- manual review;
- approval/rejection state.

## 6. Publishing / Mint

Финальный контур публикации.

Ответственность:

- подготовка media и metadata;
- IPFS upload;
- формирование mint payload;
- взаимодействие с wallet/contracts;
- фиксация post-mint state.

## Primary Data Flow

```text
User/API
  -> Gateway
  -> Orchestration
  -> Execution Router
  -> Backend Adapter
  -> Metadata
  -> QC
  -> Publishing
  -> Mint
```

## Canonical Domain Objects

Минимальный набор:

- `Asset`
- `GenerationTask`
- `Tag`
- `Annotation`
- `Signature`
- `Collection`
- `MintRequest`
- `ExecutionBackend`
- `RoutingPolicy`

## Canonical Asset Requirements

Каждый `Asset` должен содержать как минимум:

- `id`
- `source_type`
- `provider`
- `model`
- `prompt`
- optional generation parameters
- `content_uri`
- `owner_id`
- `created_at`
- `status`
- provenance fields

## Invariants

- Любой результат generation нормализуется в один canonical asset model.
- Execution-specific данные не должны ломать общий контракт чтения asset.
- Без успешной нормализации нельзя переходить к QC и publish/mint.
- Publish и mint работают только с уже зафиксированным asset state.
- Ручные annotations и QC decisions должны быть трассируемы.

## Technology Direction

На текущем этапе репозиторий не фиксирует окончательно конкретный runtime stack.

Пока зафиксировано только направление:

- web interfaces нужны;
- orchestration engine обязателен;
- execution backends будут как self-hosted, так и external API;
- object storage, relational DB и Web3 integration входят в контур системы.

Окончательный выбор transport, workflow engine и backend stack должен быть зафиксирован отдельными решениями до начала кода.

## Open Architectural Decisions

- Какой orchestration engine принят окончательно.
- Какой transport между сервисами будет базовым.
- Один backend язык или polyglot.
- Нужен ли отдельный `qc` service или достаточно модуля.
- Где проходит граница между `publishing` и `mint`.
- Какие части Web3-контура входят в MVP.

После стабилизации core‑сервисов и выхода за рамки MVP, основным пользовательским интерфейсом станет **чат‑подобная среда**, в которой:

- Каждое взаимодействие — это сообщение в потоке (промпт, сгенерированное изображение, аннотация).
- Пользователь может **рисовать поверх изображения** (регионы, маски) для inpainting или уточнения запроса.
- Возможность **подгружать внешние медиа** (референсы, стили) в контекст сессии.
- **Сравнение версий** (A/B) и выбор лучшего результата с явной обратной связью (👍/👎, рейтинг).
- Все артефакты и действия сохраняются как единая цепочка, готовая к минтингу или экспорту.

Этот слой станет основной точкой входа для пользователей (Web App) и операторов (Operator Panel), объединяя генерацию, разметку, QC и публикацию в одном бесшовном опыте.
