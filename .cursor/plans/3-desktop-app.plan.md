# Rewrite Plan for `DESCTOP_APP.md`: Tauri Desktop MVP for Testing the Existing Backend

## Summary

Переписать `DESCTOP_APP.md` не как speculative desktop product с ComfyUI/canvas/inpainting, а как документ для **реального Desktop MVP**, который команда может быстро поднять и использовать для тестирования уже существующего backend MVP.

Документ должен быть жёстко разделён на две части:

- `Desktop MVP Now`: минимальный Tauri-клиент для текущих gRPC сервисов;
- `Future Extension Path`: отдельная roadmap-секция для richer product shell, без смешивания с первой поставкой.

Зафиксированные решения:

- Tauri-приложение общается с backend через `Rust gRPC clients`;
- первая поставка ориентирована на `Windows + macOS`;
- первая версия UI включает только `Generate + asset browser + metadata editor`;
- цель первой версии: ускорить ручное тестирование и dogfooding существующего MVP, а не строить canvas-product.

## What `DESCTOP_APP.md` Must Contain

### 1. Новый фокус документа

Открытие документа должно прямо говорить:

- desktop app нужен как **developer/operator client** поверх уже реализованных сервисов;
- backend MVP уже существует;
- desktop app не заменяет backend архитектуру и не вводит новый execution path;
- первая версия не требует ComfyUI, WebSocket streaming, self-hosted executor, workflow engine, blockchain или web UI.

Нужно удалить или вынести из основной спецификации:

- reactive canvas vision как текущую цель;
- ComfyUI WebSocket architecture;
- inpainting, variation slider, compare mode;
- SDXL Turbo, ControlNet, LoRA management;
- streaming preview как обязательную функцию первой версии.

### 2. Точный scope Desktop MVP

`DESCTOP_APP.md` должен фиксировать, что первая версия умеет:

- отправить `Generate` в `execution.v1.ExecutionRouter`;
- показать статус запроса и результат генерации;
- отображать список asset через `metadata.v1.MetadataService/ListAssets`;
- открывать карточку asset через `GetAsset`;
- показывать изображение по `content_uri`;
- добавлять ручную аннотацию через `AddAnnotation`;
- добавлять ручной тег через `AddTag`;
- отображать auto tags, если они уже созданы tagging-service;
- показывать диагностическую информацию по endpoint-конфигу и ошибкам вызовов.

Первая версия не умеет:

- прямой доступ к `tagging-service`;
- редактирование изображения;
- streaming preview;
- websocket transport;
- project files/export format;
- offline mode;
- auth/roles;
- mint/publish.

### 3. Архитектура desktop-приложения

Документ должен описывать только такой runtime:

- `React + TypeScript` frontend для stateful UI;
- `Tauri Rust backend` как integration layer;
- Rust-код напрямую использует существующие gRPC proto/generated clients;
- frontend не работает с gRPC напрямую;
- frontend вызывает только Tauri commands;
- Rust backend возвращает UI-friendly DTO, а не сырые protobuf-структуры, если это упрощает UI.

Целевой поток:

1. Пользователь вводит prompt.
2. React вызывает Tauri command `generate_asset`.
3. Rust вызывает `ExecutionRouter/Generate`.
4. После ответа UI обновляет список asset и открывает детальный просмотр.
5. Для списков/деталей/редактирования UI использует команды, которые проксируют вызовы в `MetadataService`.

### 4. Public interface between UI and Tauri backend

В документе нужно зафиксировать минимальный набор Tauri commands:

- `generate_asset(prompt, preferred_provider, negative_prompt?)`
- `list_assets(limit, page_token?)`
- `get_asset(asset_id)`
- `add_annotation(asset_id, type, text, created_by)`
- `add_tag(asset_id, value, confidence?, source=manual)`
- `get_runtime_config()`
- `check_backend_health()`

Нужно зафиксировать минимальные DTO для UI:

- `AssetListItem`
- `AssetDetail`
- `TagView`
- `AnnotationView`
- `GenerateAssetResult`
- `HealthStatus`

Документ должен отдельно сказать, что UI не зависит от camelCase/proto JSON wire-shape, потому что это responsibility Rust bridge.

### 5. UI structure for first release

Первая версия должна иметь 4 экрана/зоны:

- `Generate Panel`
  prompt, preferred provider, generate button, request status, last error.
- `Assets List`
  список последних asset, created_at, provider, status.
- `Asset Detail`
  preview image, prompt, model, provider, content URI, tags, annotations.
- `Metadata Editor`
  add tag, add annotation, refresh asset.

Опционально, если хочешь чуть сильнее заточить под командное тестирование, можно включить ещё:
- `Diagnostics Panel`
  execution-router reachable, metadata reachable, configured endpoints, last gRPC errors.

Но это должно быть явно помечено как `recommended addition`, а не как обязательная часть первой поставки, если нужно удержать сроки.

## Acceptance and Test Scenarios

Документ должен завершаться не vision-разделом, а проверяемыми сценариями.

Обязательные сценарии:

- приложение стартует на Windows и macOS;
- приложение может подключиться к локальным `execution-router` и `metadata-service`;
- пользователь может сгенерировать asset через OpenRouter или echo provider;
- после Generate новый asset появляется в списке;
- детальная карточка показывает изображение, prompt, provider, model, tags, annotations;
- пользователь может добавить manual tag;
- пользователь может добавить annotation;
- ошибки backend отображаются в UI без падения приложения;
- отсутствие OpenRouter key не ломает сценарий с `echo`.

Негативные сценарии:

- metadata-service недоступен;
- execution-router недоступен;
- content URI ведёт на недоступный MinIO объект;
- Generate вернул `FAILED`;
- AddAnnotation/AddTag вернули gRPC error.

## Assumptions and Defaults

- `DESCTOP_APP.md` становится документом про **Tauri client for the existing MVP**, а не про отдельный self-hosted creative workstation.
- Основа интеграции: существующие proto из `packages/contracts/proto`.
- Базовые backend endpoints задаются через конфиг desktop app, по умолчанию `localhost:50051` и `localhost:50052`.
- `tagging-service` не имеет собственного UI-сценария в первой версии; его результат виден только через tags, пришедшие из metadata.
- Все advanced desktop ideas остаются в секции `Future Extension Path` и не входят в definition of done первой Tauri-поставки.

## Recommended document structure for the rewrite

1. `Purpose`
2. `What exists today`
3. `Desktop MVP goal`
4. `In scope`
5. `Out of scope`
6. `Architecture`
7. `Tauri backend commands`
8. `UI screens`
9. `Runtime configuration`
10. `Acceptance scenarios`
11. `Future extension path`

