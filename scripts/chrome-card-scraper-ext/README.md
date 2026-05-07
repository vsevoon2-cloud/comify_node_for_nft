# Chrome Card Image Scraper (MV3)

Парсит изображения с открытой страницы по селектору `.card-div img` (и `.card-image img`), пишет отладочные логи и сохраняет картинки через `chrome.downloads`.

## Установка (Load unpacked)

1. Открой `chrome://extensions`
2. Включи **Developer mode**
3. **Load unpacked** → выбери папку `scripts/chrome-card-scraper-ext`

## Использование

- Открой страницу с карточками.
- Нажми:
  - **Test (5)** — скачает первые 5 найденных картинок.
  - **Run** — будет периодически сканировать страницу и докачивать новые, пока не нажмёшь **Stop**.

Скачивание идёт в стандартную папку загрузок Chrome, в подпапку `card-scraper/`.

