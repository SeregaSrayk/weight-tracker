# Weight Tracker

Десктоп-приложение под Windows для трекинга похудения: вес, фото-прогресс, графики, цель, дневник калорий и беговой дорожки.

Однофайловый `.exe` без CGO/MinGW и без внешних зависимостей — данные хранятся локально в `%APPDATA%\WeightTracker\`.

<p align="center">
  <img src="docs/screenshots/hero.png" alt="Главный экран — график веса, цель, дашборды калорий и беговой дорожки" width="900">
</p>

## Возможности

- **Замеры веса** с заметками и галереей фото к каждой точке
- **График динамики** со скользящим средним, линейным трендом и линией цели на одном чарте
- **Цель** со старт/целевым весом и датой + ETA-проекция «при текущем темпе достигнешь к такой-то дате»
- **Дневник дня**: старт/стоп таймер беговой дорожки (сессия восстанавливается при перезапуске), скорость в км/ч → расчёт сожжённых ккал по формуле ACSM, поле общих калорий с быстрыми кнопками +100/+250/+500/+700
- **Дефицит и жир**: BMR по Миффлину—Сан Жеору + расход = BMR + дорожка, оценка дневного дефицита и потери жира в граммах (1 кг ≈ 7700 ккал, с учётом физпредела отдачи жира 31 ккал/кг/день)
- **Дашборд**: график веса, графики калорий и дорожки за 30 дней, линия баланса «съел − потратил»
- **Бэкап** (БД + фото) одной кнопкой и авто-бэкап по расписанию
- **Экспорт CSV** (с BOM — корректно открывается в Excel)
- **Авто-синк через папку iCloud / Google Drive** — iOS-Shortcut пишет JSON с весом в облако, приложение подхватывает и добавляет замер автоматически
- **Toast-уведомления** Windows если давно не было замера
- **System tray** со сворачиванием при закрытии и автозапуском при входе в Windows
- **Тёмная / светлая / системная** тема

### Дневник дня

<p align="center">
  <img src="docs/screenshots/day.png" alt="Таймер беговой дорожки, поле калорий, расчёт BMR/дефицита/потери жира" width="900">
</p>

### Настройки

<p align="center">
  <img src="docs/screenshots/settings1.png" alt="Профиль, тема, автозапуск, напоминания" width="450">
  <img src="docs/screenshots/settings2.png" alt="Авто-синк через папку, бэкап, экспорт CSV" width="450">
</p>

## Технологии

- **Backend:** Go 1.25+, [Wails v2](https://wails.io)
- **Database:** SQLite через [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) (pure Go, без CGO)
- **Frontend:** React 18 + TypeScript 5, Vite 6, Tailwind CSS 3, Recharts, shadcn-style компоненты на Radix
- **Системный трей:** [`fyne.io/systray`](https://pkg.go.dev/fyne.io/systray) (pure Go на Windows)
- **Windows toasts:** [`go-toast/v2`](https://git.sr.ht/~jackmordaunt/go-toast)

Структура кода — по [golang-standards/project-layout](https://github.com/golang-standards/project-layout): `main.go` в корне (для `//go:embed all:frontend/dist`), вся бизнес-логика в `internal/` (app, db, photos, backup, csvexport, foldersync, notify, paths, autostart, tray, models).

## Сборка

Требуется Go 1.25+, Node.js 18+, [Wails CLI](https://wails.io/docs/gettingstarted/installation).

```powershell
# первый раз — поставить зависимости фронта
cd frontend && npm install && cd ..

# полная сборка exe (фронт + бэкенд)
wails build

# готовый бинарь:
# build\bin\weight-tracker.exe
```

### Dev-режим

```powershell
wails dev
```

Hot reload фронта + авто-перегенерация TypeScript-биндингов на изменения Go-методов.

После добавления/изменения публичных методов на `*App`:

```powershell
wails generate module
```

## Где живут данные

`%APPDATA%\WeightTracker\`:

- `weight-tracker.db` — SQLite (WAL mode, foreign_keys ON)
- `photos\<12-hex>.<ext>` — оригиналы фото с рандомными именами

`.exe` можно копировать куда угодно — данные не пропадут. Кнопка «Открыть в проводнике» в настройках откроет эту папку.

## Авто-синк с iPhone

В настройках выбирается папка iCloud Drive / Google Drive (та, что синкается с телефоном). iOS-Shortcut пишет туда JSON-файл вида:

```json
{"weight": 75.3}
```

Опционально с явной датой:

```json
{"weight": 75.3, "ts": 1715300000, "note": "утро"}
{"weight": 75.3, "date": "2026-05-10T08:30:00Z"}
```

Если `ts`/`date` нет — используется mtime файла. Без `note` ставится `Авто-синк`. Если уже есть замер на этот день — обновляется (last write wins).

Приложение в фоне сканирует папку, добавляет замер и переносит файл в `processed/`. Сломанные файлы уходят в `failed/` рядом с `.err`-логом.

## Лицензия

MIT — см. [LICENSE](LICENSE).
