# LoRA “Hearthstone‑like Card Style” (SD 1.5) — Decision‑Complete Plan

## Summary
Треним LoRA под **SD 1.5** для “карточного” стиля (layout+рамка+палитра) на **своём датасете** (без ассетов Blizzard), треним **локально в Kohya**, интегрируем в проект так, чтобы ComfyUI брал LoRA из `./comfyui/models/loras` и она работала в нашем UI‑first pipeline (SceneCard → ingest → QC → mint).

## Dataset (свой аналог, без копирайта)
1. **Собрать 40–150 изображений** “карточек” в похожей эстетике:
   - Источники: свои рендеры/скрины из лицензированного материала + свой frame overlay, либо полностью нарисованные/сгенеренные “пустые” карточки.
   - Важно: разнообразие по персонажам/фонам/цветовым схемам; одинаковый template рамки допускается (LoRA должна её “узнавать”).
2. **Нормализация**:
   - Размер: `512x512` (старт) или `768x768` (если VRAM тянет).
   - Формат: PNG/JPG.
   - Единый кроп: центр+без чёрных полей.
3. **Капшены** (ручной минимум + авто‑шаблон):
   - На каждую картинку `.txt`.
   - Минимальный стабильный токен: `ainft_hs_cardstyle` (твой триггер).
   - Пример капшена:  
     `ainft_hs_cardstyle, fantasy card frame, mana gem, warcraft-like palette, ornate border, vignette`
4. **Скрипт капшенов (добавим в репо)**:
   - Вход: папка `dataset/` + `captions.csv` (опц.) или шаблон.
   - Выход: создаёт отсутствующие `.txt`, умеет “разнообразить” (rarity/class/mana как опциональные слова).

## Training (Kohya локально, RTX 3060 Laptop)
Фиксируем параметры под “не умереть”:
- Base model: `v1-5-pruned-emaonly.ckpt` (тот же, что в ComfyUI).
- Resolution: `512`.
- Batch size: `1`.
- Gradient accumulation: `4` (чтобы имитировать batch 4).
- Epochs: `10` (сохранять каждый epoch).
- Network dim (rank): `16` (если мало данных) или `32` (если 100+ картинок).
- Alpha: `dim/2`.
- LR: `1e-4`, scheduler: `cosine`.
- Optimizer: `AdamW8bit`.
- Precision: `fp16`, включить memory‑efficient attention/xformers (если доступно).
- Caption extension: `.txt`.

Выходы:
- `HearthstoneLikeCard_SD15_rank16.safetensors` (и/или rank32).
- `training_config.json` рядом (Kohya умеет экспорт).

## Integrate in Project / ComfyUI
1. **Хранение LoRA в репо** (как решили):
   - Папка: `./comfyui/models/loras/`
   - Compose‑mount: `./comfyui/models/loras` → `/workspace/models/loras`
2. **Workflow (SceneCard v0 SD15)**:
   - `Checkpoint Loader (v1-5-pruned-emaonly)`
   - `LoraLoader` (модель+clip) с `strength_model/clip` по умолчанию `0.7–0.9`
   - (опц.) ControlNet: pose/canny/depth (когда веса появятся)
   - `KSampler` → `VAE Decode`
   - `AINFTSceneCard` (добавляет чёрную полосу + субтитры + provenance JSON)
   - `AINFTIngestImage` + `AINFTIngestProvenance`
3. **Триггер‑токен**:
   - В промпт обязательно `ainft_hs_cardstyle` (иначе LoRA “не включится” предсказуемо).

## Test / Acceptance
1. Обученная LoRA лежит в `./comfyui/models/loras` и видна в ComfyUI (LoraLoader показывает имя).
2. Простой prompt с `ainft_hs_cardstyle` выдаёт “карточный” бордер/палитру (без чёрных кадров).
3. `AINFTSceneCard` добавляет субтитры детерминированно.
4. Ingest создаёт asset в metadata:
   - `content_uri` открывается
   - `provenance_hash` меняется при изменении subtitle_text/scene_meta
5. (Опционально) approve → mint проходит после деплоя контракта и настройки env.

## Assumptions
- Коммерческий контур: **не используем реальные ассеты Hearthstone**, только “Hearthstone‑like”.
- Сейчас ControlNet веса отсутствуют; этот план не блокируется ими (LoRA работает без ControlNet).
- GPU: RTX 3060 Laptop; параметры заточены под низкий VRAM (batch=1, grad_accum=4, rank 16/32).
