# Weight Tracker — context for Claude

Desktop app для трекинга похудения: вес, фото, графики, цель. Исходная спецификация — `docs/tz.txt`.

## Tech stack

- **Backend**: Go 1.25+, Wails v2.12 (`github.com/wailsapp/wails/v2`)
- **Database**: SQLite через `modernc.org/sqlite` (чистый Go, **без CGO** — это намеренно, чтобы exe собирался без MinGW и был самодостаточным)
- **Frontend**: React 18 + TypeScript 5, Vite 6
- **UI**: Tailwind CSS 3 + shadcn/ui-подобные компоненты (написаны вручную в `frontend/src/components/ui/`), Recharts, lucide-react, react-day-picker
- **System tray**: `fyne.io/systray` (pure Go на Windows)
- **Notifications**: `git.sr.ht/~jackmordaunt/go-toast/v2` (Windows toasts)
- **BLE / FTMS**: `tinygo.org/x/bluetooth` (pure Go на Windows через WinRT — CGO не нужно, exe остаётся самодостаточным). Используется для интеграции с беговой дорожкой по стандарту FTMS.

## Layout

Структура повторяет [golang-standards/project-layout](https://github.com/golang-standards/project-layout),
насколько это совместимо с Wails. `main.go` остаётся в корне — этого требует
`//go:embed all:frontend/dist` (embed запрещает `..` в паттернах). Вся бизнес-логика
вынесена в `internal/`.

```
weight-tracker/
├── main.go                   entry point: //go:embed frontend/dist + icon, shim *App {*app.App}
├── go.mod, go.sum, wails.json
├── internal/
│   ├── app/                  *app.App: вся логика и Wails-методы (Startup/OnDomReady/...)
│   ├── autostart/            registry HKCU\...\Run (Windows-only)
│   ├── backup/               копия БД + фото в выбранную папку
│   ├── csvexport/            экспорт в CSV (имя без коллизии со stdlib encoding/csv)
│   ├── db/                   SQLite: схема, миграции, все запросы (db.go + daily.go)
│   ├── foldersync/           авто-синк через папку iCloud / Google Drive
│   ├── models/               типы (Measurement, Goal, Settings, ...)
│   ├── notify/               обёртка над go-toast/v2
│   ├── paths/                %APPDATA%/WeightTracker/{db, photos/}
│   ├── photos/               сохранение/удаление фото + HTTP handler /photos/<name>
│   ├── treadmill/            BLE-клиент для дорожек со стандартом FTMS (см. отдельный раздел)
│   └── tray/                 systray.Run + меню Открыть/Выход
├── frontend/
│   ├── src/
│   │   ├── App.tsx                  главный layout, Tabs, Dialogs
│   │   ├── main.tsx                 root render
│   │   ├── style.css                Tailwind directives + CSS vars темы
│   │   ├── components/              feature-компоненты
│   │   │   ├── ui/                  shadcn-style примитивы
│   │   │   ├── MeasurementForm.tsx, MeasurementsTable.tsx, WeightChart.tsx,
│   │   │   ├── PhotosGallery.tsx, GoalCard.tsx, GoalDialog.tsx,
│   │   │   ├── DailyPanel.tsx, DailyCharts.tsx, SettingsPanel.tsx
│   │   ├── lib/                     format, stats, theme, utils, calories, streak
│   │   ├── hooks/use-toast.ts, use-confirm.tsx
│   │   └── wailsjs/                 СГЕНЕРИРОВАНО, не редактировать вручную
│   ├── public/                      статика, попадает в dist/ как есть
│   ├── package.json, tailwind.config.js, vite.config.ts, tsconfig.json
├── build/
│   ├── windows/icon.ico             используется Wails и `//go:embed` в main.go
│   └── bin/weight-tracker.exe        результат `wails build`
└── docs/
    └── tz.txt                       исходное ТЗ
```

### Зачем shim `main.App { *app.App }`

Wails namespace для биндингов = имя Go-пакета, в котором живёт связанный тип.
Если бы `App` сидел прямо в `internal/app`, фронт ловил бы биндинги в
`wailsjs/go/app/App` и `window.go.app.App.X()`. Чтобы оставить namespace `main`
(и не тащить переименования по фронту), `main.go` объявляет shim-тип
`type App struct { *app.App }` — методы промоутятся через embedding, reflection
видит тип в пакете `main`, фронт продолжает импортировать
`wailsjs/go/main/App`.

## Команды

Из корня проекта:

```powershell
# Полная сборка exe (frontend + backend)
wails build

# Дев-режим (hot reload фронта, авто-перегенерация биндингов)
wails dev

# Перегенерировать TS-биндинги после изменения публичных методов *App или типов
wails generate module
```

Из `frontend/`:

```bash
npm install        # после изменения package.json
npm run build      # только фронт (tsc + vite build)
```

`go build ./...` без `wails build` тоже работает, но без шага сборки фронта — пустой `frontend/dist/` приведёт к падению на `//go:embed all:frontend/dist`.

## Где данные

- **БД и фото — НЕ рядом с exe**, а в `%APPDATA%/WeightTracker/`:
  - `weight-tracker.db` — SQLite (WAL mode, foreign_keys ON)
  - `photos/<12-hex>.<ext>` — оригиналы фото с рандомными именами
- Это позволяет копировать exe куда угодно без потери данных. Кнопка «Открыть в проводнике» в настройках открывает эту папку.

## Схема БД

```sql
measurements          -- основная таблица
  id, date(unix sec), weight(kg), note, photo_path(LEGACY, не используется), created_at

measurement_photos    -- many-to-many фото к замеру (FK ON DELETE CASCADE)
  id, measurement_id, photo_path, sort_order

goal                  -- ровно одна строка (id=1)
  start_weight, target_weight, start_date, target_date, updated_at

settings              -- key/value
  key, value          -- bool сериализуется как "0"/"1", числа как строки

daily_logs            -- запись на день: калории и сумма секунд дорожки
  date(unix sec, локальный полдень), calories, treadmill_seconds, updated_at

treadmill_sessions    -- отдельные сессии беговой дорожки
  id, date, start_at, end_at(NULL = активная), seconds, speed_kmh
```

**Миграции** (в `internal/db.Open`): старый `measurements.photo_path` копируется в
`measurement_photos` через `INSERT ... NOT EXISTS` (идемпотентно), плюс
`addColumnIfMissing` добавляет `speed_kmh` в `treadmill_sessions`.

## Wails-специфика

- `//go:embed all:frontend/dist` в `main.go` — встраивает фронт целиком. **Префикс `all:`** важен (включает скрытые файлы). Embed-паттерн не допускает `..`, поэтому файл с директивой обязан быть в корне.
- `//go:embed build/windows/icon.ico` тоже в `main.go` — байты передаются в `tray.Start(iconBytes, ...)`.
- `AssetServer.Handler = photos.Handler` — обслуживает `/photos/<rel>` напрямую с диска. Всё остальное идёт из embedded `frontend/dist`. Так фронт может делать `<img src="/photos/abc.jpg" />` без base64.
- Все экспортируемые методы на `*app.App` (промоутятся в `*main.App`) автоматически становятся доступны во фронте через `frontend/wailsjs/go/main/App`. Аргументы и возвращаемые значения — через JSON.
- `OnBeforeClose` возвращает `bool`: `true` = блокирует закрытие. Используется для «свернуть в трей вместо выхода».
- `OnDomReady` — фронт загрузился. Тут прячем окно если стартовали с `--minimized`.

## Tray и autostart

- Трей запускается ДО `wails.Run` в горутине. `getCtx` lazy — `app.ctx` появляется в `Startup`. Меню «Открыть» вызывает `runtime.WindowShow` + `WindowUnminimise`.
- «Выход» в трее ставит `app.actuallyQuitting=true` и зовёт `runtime.Quit`. Без этого флага `OnBeforeClose` снова бы спрятал окно.
- Autostart НЕ хранится в нашей БД — источник истины это registry `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\WeightTracker`. `App.GetSettings` читает реестр (`autostart.Enabled()`); `App.UpdateSettings` пишет (`autostart.Set(bool)`) + БД.
- Запись в реестре имеет вид `"<exe>" --minimized`. Принимаются также `--minimize`, `--tray` (см. `main.go`).

## Frontend-конвенции

- Алиас `@/` → `frontend/src/`. Использовать в импортах: `import { Button } from '@/components/ui/button'`.
- Тема: класс `dark` на `<html>`. CSS-переменные `--background`, `--foreground` и т.д. в `style.css`. `lib/theme.ts` применяет тему по настройке (`light`/`dark`/`system`).
- Русский UI. Даты форматируются через `date-fns/locale/ru` в `lib/format.ts`.
- Дата хранится как unix seconds. `unixFromDate(d)` снэпит на локальный полдень — чтобы избежать ухода даты при разнице часовых поясов.
- DatePicker во всех формах: `@/components/ui/date-picker` (popover + calendar на react-day-picker v9).
- Фото в JSX: ``<img src={`/photos/${m.photoPaths[0]}`} />``. На время сборки/дев-режима путь работает одинаково — Wails AssetServer обслуживает.
- Toast (внутриприложенческий, не Win-toast): `useToast()` хук, `<Toaster />` в `App.tsx`.
- Типы из Go импортируются как `import type { models } from '../wailsjs/go/models'`, дальше `models.Measurement`, `models.Settings` и т.д. Методы App — `from '../wailsjs/go/main/App'`.

## Settings

Источники настроек:

| Поле               | Где хранится                                | Default      |
|--------------------|---------------------------------------------|--------------|
| theme              | settings table                              | "system"     |
| reminderDays       | settings table (0 = выкл)                   | 14           |
| backupDir          | settings table                              | ""           |
| autoBackupDays     | settings table (0 = выкл)                   | 7            |
| closeToTray        | settings table (bool как "0"/"1")           | true         |
| autostart          | **Windows registry**, не в БД               | false        |
| sex, heightCm, birthYear | settings table                        | "", 0, 0     |
| syncFolder, syncEnabled, syncIntervalSeconds | settings table          | "", false, 30 |
| lastReminderAt, lastBackupAt, lastFolderSyncAt | settings table (unix) | 0            |

Background-задачи (`backgroundChecks`): через 2 сек после старта проверяет, не пора ли напомнить или сделать авто-бэкап. `folderSyncLoop` параллельно пуллит папку синка.

## Treadmill — управление беговой дорожкой (FTMS)

Пакет `internal/treadmill/` — BLE-клиент для дорожек, вещающих стандартный
**FTMS** (Fitness Machine Service, UUID `0x1826`). Используется тестовая
модель Orlauf Owl (BLE-имя `YPTM5c8720`, чипсет YPT) — у неё на консоли
полный набор стандартных характеристик включая Control Point, поэтому
проверки в этом пакете максимально привязаны к спецификации, без OEM-хаков.

Пакет полностью независим от Wails и `*app.App`: это чистый Go-модуль с
коллбэками. Все Wails-методы и UI пишутся в `internal/app/`, поверх него.

### Что умеет

**Lifecycle:**

| Метод | Делает |
|---|---|
| `New() *Client` | создать клиента (адаптер — `bluetooth.DefaultAdapter`) |
| `Enable() error` | разбудить BLE-адаптер (на Windows инициализирует WinRT) |
| `Scan(ctx, duration) ([]Device, error)` | вернуть устройства, advertising-щие FTMS |
| `Connect(ctx, address) error` | GATT-сессия, discover, подписки, чтение Feature/SpeedRange |
| `Disconnect() error` | закрыть сессию |
| `State() ConnState` | `disconnected → scanning → connecting → connected → controlled` |

**Подписки (коллбэки на BLE-горутине, держать короткими):**

- `OnData(func(Data))` — каждый кадр `0x2ACD`: скорость, дистанция, время, калории, темп, ЧСС, MET (поля с `Has*` флагами).
- `OnStatus(func(Status))` — события `0x2ADA`: старт пользователем, стоп, изменение целевой скорости/времени/дистанции.
- `OnTrainingStatus(func(TrainingStatus))` — `0x2AD3`: warming up / idle / cool down / interval / ...
- `OnStateChange(func(ConnState))` — для драйва UI-индикатора подключения.

**Capabilities (валидно после Connect):**

- `Feature() Feature` — типизированная битмаска из `0x2ACC`: что дорожка поддерживает (Average Speed, Inclination, Speed Target Setting, Targeted Distance, …).
- `SpeedRange() SpeedRange` — `{Min, Max, Increment}` в км/ч из `0x2AD4`.

**Управление (требует предварительного `RequestControl`):**

| Метод | Op | Зависит от Feature |
|---|---|---|
| `RequestControl(ctx)` | `0x00` | всегда |
| `Reset(ctx)` | `0x01` | всегда |
| `SetTargetSpeed(ctx, kmh)` | `0x02` | `SpeedTargetSettingSupported` |
| `Start(ctx)` | `0x07` | всегда |
| `Stop(ctx)` / `Pause(ctx)` | `0x08` | всегда |
| `SetTargetDistance(ctx, meters)` | `0x0B` | `TargetedDistanceSupported` |
| `SetTargetTime(ctx, seconds)` | `0x0C` | `TargetedTrainingTimeSupported` |

Каждая команда пишет в Control Point `0x2AD9` и **синхронно ждёт INDICATE-ответ** (таймаут 3 с). Возврат `nil` означает `ControlResult == ResultSuccess`. Любой другой код спека (`InvalidParameter`, `ControlNotPermitted`, …) превращается в `error` с человекочитаемым текстом.

**Программа тренировки:**

```go
client.RunProgram(ctx, []treadmill.Segment{
    {SpeedKmh: 4.0, Duration: 5 * time.Minute},  // разминка
    {SpeedKmh: 6.0, Duration: 20 * time.Minute}, // основная часть
    {SpeedKmh: 4.0, Duration: 5 * time.Minute},  // заминка
})
```

Простой последовательный раннер: на каждом шаге зовёт `SetTargetSpeed` и ждёт `Duration`. Отмена через `ctx` — программа прерывается, но дорожку **не останавливает** (это решение app-слоя; иногда пользователь хочет дальше бежать вручную). Если нужен авто-стоп после программы — вызвать `Stop` руками.

### Парсеры (frames.go)

Все низкоуровневые парсеры (`parseTreadmillData`, `parseStatus`, `parseFeature`, …) — приватные функции, покрытые юнит-тестами на синтетических кадрах (`frames_test.go`). Гочи спеки уже учтены:

- В Treadmill Data **бит 0 флагов инвертирован**: `0` = Instantaneous Speed присутствует, `1` = отсутствует (More Data). Каждый второй разработчик ошибается на этом.
- Total Distance — `uint24` little-endian, не `uint32` и не `uint16`.
- Energy — три поля подряд: `uint16` total + `uint16` per_hour + `uint8` per_minute.
- Feature — две битмаски по 4 байта: Fitness Machine Features и Target Setting Features (читать обе).

### Как использовать из `*app.App`

Шаблон интеграции (не реализовано, для будущей feature):

```go
type App struct {
    // ... существующие поля
    treadmill *treadmill.Client
}

func (a *App) Startup(ctx context.Context) {
    // ... существующая инициализация
    a.treadmill = treadmill.New()
    _ = a.treadmill.Enable() // не падать если BLE недоступен
    a.treadmill.OnData(a.onTreadmillData)        // писать в treadmill_sessions
    a.treadmill.OnStateChange(a.onTreadmillState) // эмитить событие во фронт
}

// Wails-методы — простые обёртки, фронт зовёт через wailsjs/go/main/App
func (a *App) TreadmillScan() ([]treadmill.Device, error) { ... }
func (a *App) TreadmillConnect(address string) error      { ... }
func (a *App) TreadmillStart() error                       { ... }
func (a *App) TreadmillStop() error                        { ... }
func (a *App) TreadmillSetSpeed(kmh float64) error         { ... }
func (a *App) TreadmillRunProgram(segs []treadmill.Segment) error { ... }
```

После добавления методов — `wails generate module`, и они появятся в `frontend/wailsjs/go/main/App.d.ts`.

**Авто-запись сессии** (минимальная feature): в `OnData` коллбэке — если скорость > 0 и нет открытой сессии, создать строку в `treadmill_sessions` (`start_at = now`); обновлять `seconds` и итоговую скорость по последним пакетам; если скорость = 0 более 30 с — закрыть `end_at`. Для дистанции стоит добавить колонку `distance_m` в `treadmill_sessions` (опционально, миграцией через `addColumnIfMissing`).

### Гочи модуля

- **`Enable()` может молча залогировать, что адаптера нет** — это нормально на машине без BLE. Не валите Startup, просто оставляйте `treadmill.State() == StateDisconnected`.
- **`Scan` фильтрует по advertising-у service UUID**. Некоторые дорожки advertising-ят только короткое имя без UUID — тогда они не попадут в результат. На Orlauf Owl проверено: advertising включает `0x1826`. Если в будущем будет другая модель и фильтрация лишняя — убрать `HasServiceUUID` проверку.
- **Connect не делает auto-reconnect**. Если нужна устойчивость к разрывам — обернуть в горутину на app-слое (`for { Connect; <-disconnect; sleep }`).
- **Control Point write блокирующий**. Не звать из коллбэков (`OnData/OnStatus`) — будет deadlock, потому что коллбэк держится той же BLE-горутиной. Если нужно отреагировать на событие командой — запустить горутину.
- **Тестировать без устройства можно**: парсеры покрыты `frames_test.go`. BLE-слой проверяется только с реальной дорожкой (или симулятором типа GATTacker / nRF Connect в advertising mode).

### Зависимости

`tinygo.org/x/bluetooth` на Windows завязан на `github.com/saltosystems/winrt-go` — **pure Go, без CGO**. Это сохраняет ключевое инвариант проекта: exe собирается одной командой `wails build` без MinGW и тащится в одном файле.

Не подтаскивать `github.com/go-ble/ble` или `tinygo.org/x/bluetooth` ветки с CGO-зависимыми бэкендами (BlueZ на Linux, CoreBluetooth на macOS) — Windows-only сборка проекта в этом не нуждается.

## Гочи / на что не наступать

1. **Не редактировать `frontend/wailsjs/`** — это сгенерированное. Меняешь Go-методы → `wails generate module`.
2. **`go build` падает на `//go:embed`**, если `frontend/dist/` пустой. Сначала `npm run build` (или сразу `wails build`).
3. **Регистр в Wails**: только экспортируемые методы (`Foo`, не `foo`) видны фронту.
4. **Photos cleanup**: при удалении замера сначала вытащить пути фото из БД (`db.DeleteMeasurement` возвращает их), потом удалить файлы с диска (`photos.Delete`). См. `App.DeleteMeasurement` в `internal/app/app.go`.
5. **fyne.io/systray на Windows**: pure-Go, CGO не нужен. На macOS/Linux потребовался бы — нам не критично.
6. **modernc.org/sqlite vs mattn/go-sqlite3**: используем первый, чтобы не тащить CGO. DSN через query-параметры: `?_pragma=journal_mode(WAL)`.
7. **photos.Handler пути**: имя фото — 12 hex байт + расширение, не содержит слешей. Хендлер режет любые пути с `..`, `/`, `\` — это умышленная защита.
8. **Shim `main.App`**: добавлять новые методы для фронта нужно на `*app.App` в `internal/app/`, они автоматически промоутятся в `main.App` через embedding. Не нужно дублировать вручную в `main.go`.
