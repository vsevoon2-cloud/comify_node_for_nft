Вот описание **MVP версии** AI-NFT Factory, сфокусированное на быстром запуске и тестировании разработчиком прямо из локального окружения.

---

## 🧪 AI-NFT Factory · Developer MVP

**Цель**: Дать разработчику возможность «пощупать» полный цикл работы платформы, от генерации изображения до его разметки, **без фронтенда, без блокчейна, без Kubernetes**.

Все взаимодействие происходит через **gRPC / REST** вызовы, которые можно отправлять из Postman, curl, grpcurl или прямо из IDE.

---

### 1. Что входит в MVP

| Компонент | Реализация | Назначение |
|-----------|------------|------------|
| **Execution Router** | Go (минимальный) | Принимает запрос на генерацию, выбирает между двумя моками: `OpenRouter` (реальный API) и `echo-backend` (возвращает тестовую картинку) |
| **OpenRouter Adapter** | Go | Отправляет prompt → OpenRouter API (модель `flux/schnell` или `dall-e-3`), получает URL картинки, скачивает и сохраняет в MinIO |
| **Metadata Service** | Go | Хранит Asset, Tags, Annotations в PostgreSQL. gRPC API для CRUD |
| **Self-Hosted Mock** | (не нужен) | В MVP используем только внешнее API для простоты |
| **MinIO** | Docker | Объектное хранилище для сгенерированных изображений |
| **PostgreSQL** | Docker | Основная база данных |
| **Temporal** | (опционально) | В MVP можно обойтись прямыми синхронными вызовами (без workflow) |

---

### 2. Архитектура MVP (упрощённая)

```
[Dev CLI / grpcurl]
        │
        ▼
[Execution Router :50051]  (gRPC)
        │
        ├──► OpenRouter API (HTTP)
        │         │
        │         ▼
        │    [MinIO] ◄── сохраняем картинку
        │
        └──► [Metadata Service :50052] (gRPC)
                  │
                  ▼
             [PostgreSQL]
```

---

### 3. Что сможет делать разработчик

#### 3.1 Генерация изображения
```bash
grpcurl -plaintext -d '{
  "prompt": "cyberpunk cat in neon city",
  "mode": "API",
  "preferred_provider": "openrouter"
}' localhost:50051 execution.ExecutionRouter/Generate
```

**Ответ:**
```json
{
  "task_id": "abc-123",
  "asset_id": "uuid-asset",
  "status": "COMPLETED",
  "content_uri": "http://localhost:9000/assets/uuid-asset.png"
}
```

#### 3.2 Получение метаданных Asset
```bash
grpcurl -plaintext -d '{"asset_id": "uuid-asset"}' localhost:50052 metadata.MetadataService/GetAsset
```

**Ответ:**
```json
{
  "id": "uuid-asset",
  "prompt": "cyberpunk cat in neon city",
  "content_uri": "http://localhost:9000/assets/uuid-asset.png",
  "tags": [
    {"value": "cyberpunk", "confidence": 0.95, "source": "auto"},
    {"value": "cat", "confidence": 0.89, "source": "auto"}
  ],
  "annotations": []
}
```

#### 3.3 Добавление ручной аннотации (тег или комментарий)
```bash
grpcurl -plaintext -d '{
  "asset_id": "uuid-asset",
  "type": "COMMENT",
  "text": "Need better lighting",
  "created_by": "dev@local"
}' localhost:50052 metadata.MetadataService/AddAnnotation
```

#### 3.4 Запрос списка всех Asset'ов (с пагинацией)
```bash
grpcurl -plaintext -d '{"limit": 10}' localhost:50052 metadata.MetadataService/ListAssets
```

---

### 4. Запуск MVP одной командой

**Требования:**
- Docker и Docker Compose
- Go 1.22+ (для локальной разработки, но сервисы будут в контейнерах)
- API ключ OpenRouter (сохранён в `.env`)

**docker-compose.mvp.yaml:**
```yaml
version: '3.8'
services:
  postgres:
    image: postgres:15
    environment:
      POSTGRES_DB: ainfactory
      POSTGRES_USER: ainfactory
      POSTGRES_PASSWORD: ainfactory
    ports:
      - "5432:5432"
    volumes:
      - pgdata:/var/lib/postgresql/data

  minio:
    image: minio/minio
    command: server /data --console-address ":9001"
    environment:
      MINIO_ROOT_USER: minioadmin
      MINIO_ROOT_PASSWORD: minioadmin
    ports:
      - "9000:9000"
      - "9001:9001"
    volumes:
      - miniodata:/data

  execution-router:
    build: ./services/go/execution-router
    environment:
      OPENROUTER_API_KEY: ${OPENROUTER_API_KEY}
      MINIO_ENDPOINT: minio:9000
      METADATA_SERVICE_ADDR: metadata:50052
    ports:
      - "50051:50051"
    depends_on:
      - minio
      - metadata

  metadata:
    build: ./services/go/metadata
    environment:
      DB_DSN: postgres://ainfactory:ainfactory@postgres:5432/ainfactory?sslmode=disable
    ports:
      - "50052:50052"
    depends_on:
      - postgres

volumes:
  pgdata:
  miniodata:
```

**Запуск:**
```bash
echo "OPENROUTER_API_KEY=sk-or-v1-..." > .env
docker-compose -f docker-compose.mvp.yaml up -d
```

---

### 5. Минимальная реализация сервисов (скелет)

#### 5.1 Execution Router (Go) – ключевые фрагменты

```go
// router.go
type Server struct {
    openRouterClient *OpenRouterClient
    minioClient      *minio.Client
    metadataClient   pb.MetadataServiceClient
}

func (s *Server) Generate(ctx context.Context, req *pb.GenerateRequest) (*pb.GenerateResponse, error) {
    // 1. Вызвать OpenRouter API
    imageBytes, err := s.openRouterClient.Generate(ctx, req.Prompt)
    if err != nil {
        return nil, err
    }

    // 2. Загрузить в MinIO
    assetID := uuid.New().String()
    objectName := fmt.Sprintf("assets/%s.png", assetID)
    _, err = s.minioClient.PutObject(ctx, "assets", objectName, bytes.NewReader(imageBytes), int64(len(imageBytes)), minio.PutObjectOptions{})
    if err != nil {
        return nil, err
    }

    // 3. Создать запись в Metadata Service
    asset := &metadataPb.Asset{
        Id:          assetID,
        Prompt:      req.Prompt,
        ContentUri:  fmt.Sprintf("http://minio:9000/assets/%s", objectName),
        SourceType:  "API",
        Provider:    "openrouter",
        Model:       "flux/schnell",
    }
    _, err = s.metadataClient.CreateAsset(ctx, &metadataPb.CreateAssetRequest{Asset: asset})
    if err != nil {
        return nil, err
    }

    return &pb.GenerateResponse{
        TaskId:  uuid.New().String(),
        AssetId: assetID,
        Status:  "COMPLETED",
    }, nil
}
```

#### 5.2 Metadata Service (Go) – ключевые методы

- `CreateAsset`
- `GetAsset`
- `AddAnnotation`
- `ListAssets`

База данных PostgreSQL с таблицами `assets`, `tags`, `annotations` (как в основной спецификации).

---

### 6. Сценарий для разработчика (после запуска)

1. **Генерируем 5 изображений** с разными промптами через скрипт или `grpcurl`.
2. **Смотрим в MinIO Console** (`http://localhost:9001`) – видим сохранённые файлы.
3. **Вызываем `ListAssets`** – получаем список с метаданными.
4. **Добавляем вручную аннотации** к нескольким Asset'ам.
5. **Проверяем в БД** (`psql`) наличие записей в таблицах `annotations`, `tags`.
6. **Модифицируем код Execution Router** – добавляем второй провайдер (например, Stability AI) и проверяем работу fallback-логики, перезапуская контейнер.

---

### 7. Что **не** входит в MVP

- ❌ Temporal Workflow Engine
- ❌ Self-Hosted Executor (ComfyUI)
- ❌ Web UI
- ❌ Blockchain / IPFS
- ❌ Автоматическое тегирование через Florence-2 (можно добавить позже как отдельный контейнер)
- ❌ Полноценный API Gateway

---

### 8. Следующие шаги после MVP

1. Подключить **Temporal** для асинхронной обработки и повторных попыток.
2. Добавить **Self-Hosted Executor** (Python) и протестировать гибридный режим.
3. Написать простой Web UI на Next.js для визуального тестирования.

Такой MVP даст команде **живой каркас** системы, на котором можно отлаживать взаимодействие сервисов, контракты gRPC и бизнес-логику, не дожидаясь полной реализации всех компонентов.