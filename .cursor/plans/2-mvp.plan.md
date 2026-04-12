---
name: ""
overview: ""
todos: []
isProject: false
---

# AI-NFT Factory Developer MVP Plan

## Summary

Собрать локально запускаемый MVP без фронтенда, блокчейна и Kubernetes, в котором разработчик проходит полный цикл `generate -> store -> auto-tag -> annotate -> list/get` через `gRPC-first` интерфейсы.

Зафиксированные решения для MVP:

- orchestration отсутствует: всё выполняется синхронно внутри запросов, без `Temporal` и без `Celery`;

- основной внешний интерфейс: `gRPC`;

- `publish/mint/Web3` полностью вне MVP;

- execution включает `OpenRouter` и локальный `echo image mock` для fallback и отладки;

- auto-tagging входит в MVP как отдельный реальный `Florence-2` tagging service;

- `content_uri` хранится как HTTP URL MinIO.

## Key Changes

### 1. Архитектурный срез MVP

MVP состоит из 6 runtime-компонентов:

- `execution-router` на Go: принимает `Generate`, выбирает backend, получает изображение, кладёт в MinIO, вызывает tagger, создаёт asset в metadata.

- `metadata-service` на Go: canonical owner для `Asset`, `Tag`, `Annotation`; хранение в PostgreSQL; gRPC CRUD.

- `openrouter-adapter` как модуль внутри `execution-router`, не отдельный сервис.

- `echo-backend` как локальный mock provider: возвращает детерминированную тестовую картинку по gRPC или через in-process adapter.

- `tagging-service` как отдельный Python-сервис с `Florence-2`: принимает URI или bytes, возвращает теги.

- инфраструктура: `PostgreSQL`, `MinIO`, `docker-compose.mvp.yaml`.

В MVP нет:

- workflow engine;

- gateway;

- user/auth service;

- publish/mint/IPFS;

- web UI;

- self-hosted image generation.

### 2. Контракты и интерфейсы

Нужно зафиксировать два gRPC контракта.

`execution.ExecutionRouter`:

- `Generate(GenerateRequest) -> GenerateResponse`

Минимальный `GenerateRequest`:

- `prompt`

- `mode` со значением `API` или `AUTO`

- `preferred_provider`

- опционально `negative_prompt`

Минимальный `GenerateResponse`:

- `task_id`

- `asset_id`

- `status`

- `content_uri`

- `provider_used`

- `model_used`

`metadata.MetadataService`:

- `CreateAsset`

- `GetAsset`

- `ListAssets`

- `AddAnnotation`

- `AddTag`

- опционально `ListAnnotations` и `ListTags`, если не хочется перегружать `GetAsset`

`tagging.TaggingService`:

- `GenerateTags(GenerateTagsRequest) -> GenerateTagsResponse`

Минимальные типы:

- `Asset`: `id`, `prompt`, `content_uri`, `source_type`, `provider`, `model`, `status`, `created_at`

- `Tag`: `id`, `asset_id`, `value`, `confidence`, `source`

- `Annotation`: `id`, `asset_id`, `type`, `text`, `created_by`, `created_at`

Для MVP убрать из канонической модели:

- `MintRequest`

- `Collection`

- `Signature`

- publish/mint state

### 3. Поведение системы

Поток `Generate`:

1. `execution-router` валидирует запрос.

2. Выбирает provider:

   `preferred_provider=openrouter` -> OpenRouter.

   Ошибка/таймаут OpenRouter -> fallback в `echo-backend`.

3. Получает изображение как bytes.

4. Загружает объект в MinIO в bucket `assets`.

5. Формирует canonical `content_uri` вида `http://localhost:9000/assets/<asset-id>.png`.

6. Вызывает `tagging-service`, получает auto tags.

7. Вызывает `metadata-service/CreateAsset` с asset и auto tags.

8. Возвращает `GenerateResponse` со статусом `COMPLETED`.

Поведение `echo-backend`:

- не требует внешних ключей;

- возвращает валидную PNG-картинку фиксированного формата;

- в metadata должен быть явно виден `provider=echo` и `source_type=mock`.

Поведение `tagging-service`:

- Florence-2 используется только для auto tags;

- captions, region annotations и QC не входят в MVP;

- при ошибке tagger generation не падает целиком:

  asset всё равно сохраняется, но без auto tags, а ошибка логируется.

### 4. Хранилища и runtime

PostgreSQL:

- таблица `assets`

- таблица `tags`

- таблица `annotations`

Минимальные инварианты:

- `assets.id` UUID primary key;

- `tags.asset_id` и `annotations.asset_id` с FK на `assets.id`;

- удаление asset в MVP не требуется, значит soft-delete не нужен;

- `source` для tag: `auto | manual`.

MinIO:

- один bucket `assets`;

- object key: `assets/<asset-id>.png`;

- bucket создаётся при старте или init logic.

Compose-окружение:

- `postgres`

- `minio`

- `execution-router`

- `metadata`

- `tagging-service`

`echo-backend` можно сделать:

- либо как встроенный adapter в `execution-router`;

- либо как отдельный контейнер только если нужен сетевой fallback path.

Для MVP рекомендован встроенный adapter, чтобы не плодить инфраструктуру.

## Test Plan

### Основные сценарии

- `Generate` через OpenRouter создаёт asset, файл в MinIO и auto tags в PostgreSQL.

- `Generate` при недоступном OpenRouter падает в `echo-backend` и всё равно создаёт asset.

- `GetAsset` возвращает metadata вместе с tags и annotations.

- `AddAnnotation` создаёт ручную аннотацию и она видна в `GetAsset`.

- `ListAssets(limit=10)` возвращает список с пагинацией без ошибок.

- `tagging-service` успешно возвращает auto tags для сгенерированного изображения.

### Ошибки и деградация

- отсутствие `OPENROUTER_API_KEY` не ломает локальную разработку, если используется `echo-backend`;

- ошибка MinIO приводит к ошибке `Generate`, asset в БД не создаётся;

- ошибка `metadata-service` после успешной загрузки в MinIO должна быть обработана явно:

  либо удалять объект best-effort, либо логировать orphaned object; для MVP рекомендован best-effort delete;

- ошибка `tagging-service` не должна ломать generation, если изображение уже получено и сохранено.

### Acceptance criteria

- `docker compose -f docker-compose.mvp.yaml up` поднимает все сервисы;

- разработчик может выполнить сценарии `Generate`, `GetAsset`, `AddAnnotation`, `ListAssets` через `grpcurl`;

- MinIO console показывает сохранённые изображения;

- в PostgreSQL видны записи в `assets`, `tags`, `annotations`;

- OpenRouter можно отключить, и fallback через `echo-backend` остаётся рабочим.

## Assumptions

- Go используется для `execution-router` и `metadata-service`.

- Python используется только для `Florence-2` tagging service.

- REST не реализуется в первой итерации MVP, несмотря на упоминание `gRPC / REST`; в план закладывается только `gRPC-first`.

- `Temporal`, `Celery`, QC, blockchain, IPFS, wallet и frontend полностью исключаются из MVP.

- `MVP.md` и общая архитектура должны быть пересинхронизированы под этот срез: без `mint`, без `workflow`, с `Florence-2` как единственным ML-сервисом помимо generation provider.