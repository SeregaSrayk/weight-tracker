import { useEffect, useState } from 'react'
import { Bell, Cloud, Download, FolderOpen, Footprints, HardDrive, Loader2, Moon, Sun, Monitor, Power, RefreshCw, User } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { useToast } from '@/hooks/use-toast'
import { fmtDate } from '@/lib/format'
import type { Theme } from '@/lib/theme'
import {
  BackupNow,
  ExportCSV,
  GetAppPaths,
  OpenAppDataFolder,
  OpenSyncSubfolder,
  PickBackupDir,
  PickSyncFolder,
  ScanSyncFolderNow,
  TestNotification,
  UpdateSettings,
} from '../../wailsjs/go/main/App'
import type { models } from '../../wailsjs/go/models'

type Props = {
  settings: models.Settings
  onSettingsChange: (s: models.Settings) => void
}

export function SettingsPanel({ settings, onSettingsChange }: Props) {
  const { toast } = useToast()
  const [busy, setBusy] = useState<string | null>(null)
  const [paths, setPaths] = useState<models.AppPaths | null>(null)

  useEffect(() => {
    GetAppPaths().then(setPaths).catch(() => undefined)
  }, [])

  async function persist(next: models.Settings) {
    onSettingsChange(next)
    try {
      await UpdateSettings(next)
    } catch (e: any) {
      toast({ title: 'Не удалось сохранить', description: e?.message ?? String(e), variant: 'destructive' })
    }
  }

  async function handlePickBackupDir() {
    setBusy('pick')
    try {
      const dir = await PickBackupDir()
      if (dir) await persist({ ...settings, backupDir: dir } as models.Settings)
    } finally {
      setBusy(null)
    }
  }

  async function handleBackupNow() {
    setBusy('backup')
    try {
      const target = await BackupNow()
      if (target) {
        toast({ title: 'Бэкап готов', description: target })
        await persist({ ...settings, lastBackupAt: Math.floor(Date.now() / 1000), backupDir: settings.backupDir || target.replace(/[\\/][^\\/]+$/, '') } as models.Settings)
      }
    } catch (e: any) {
      toast({ title: 'Бэкап не удался', description: e?.message ?? String(e), variant: 'destructive' })
    } finally {
      setBusy(null)
    }
  }

  async function handleTestNotification() {
    setBusy('notif')
    try {
      await TestNotification()
      toast({ title: 'Уведомление отправлено', description: 'Проверь системный трей Windows' })
    } catch (e: any) {
      toast({ title: 'Не удалось', description: e?.message ?? String(e), variant: 'destructive' })
    } finally {
      setBusy(null)
    }
  }

  async function handlePickSyncFolder() {
    setBusy('sync-pick')
    try {
      const dir = await PickSyncFolder()
      if (dir) await persist({ ...settings, syncFolder: dir } as models.Settings)
    } finally {
      setBusy(null)
    }
  }

  async function handleSyncScanNow() {
    setBusy('sync-scan')
    try {
      const res = await ScanSyncFolderNow()
      if (res.error) {
        toast({ title: 'Скан не удался', description: res.error, variant: 'destructive' })
        return
      }
      const parts: string[] = []
      if (res.added > 0) parts.push(`+${res.added} добавлено`)
      if (res.skipped > 0) parts.push(`${res.skipped} пропущено`)
      if (res.failed > 0) parts.push(`${res.failed} ошибок`)
      toast({
        title: parts.length ? parts.join(', ') : 'Новых файлов нет',
        description: res.files && res.files.length ? res.files.slice(0, 5).join('\n') : undefined,
      })
      onSettingsChange({ ...settings, lastFolderSyncAt: res.lastScan } as models.Settings)
    } catch (e: any) {
      toast({ title: 'Скан не удался', description: e?.message ?? String(e), variant: 'destructive' })
    } finally {
      setBusy(null)
    }
  }


  async function handleExport() {
    setBusy('export')
    try {
      const path = await ExportCSV()
      if (path) toast({ title: 'CSV сохранён', description: path })
    } catch (e: any) {
      toast({ title: 'Экспорт не удался', description: e?.message ?? String(e), variant: 'destructive' })
    } finally {
      setBusy(null)
    }
  }

  const currentYear = new Date().getFullYear()
  const age = settings.birthYear > 0 ? currentYear - settings.birthYear : 0

  return (
    <div className="space-y-6">
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2"><User className="h-5 w-5" /> Профиль</CardTitle>
          <CardDescription>
            Нужно для расчёта BMR (базового расхода) и дневного дефицита калорий
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center gap-2">
            <Label className="w-32 shrink-0">Пол</Label>
            <div className="inline-flex rounded-md border border-input p-1 bg-muted">
              {([
                { v: 'male', l: 'Мужской' },
                { v: 'female', l: 'Женский' },
              ] as const).map((opt) => (
                <button
                  key={opt.v}
                  onClick={() => persist({ ...settings, sex: opt.v } as models.Settings)}
                  className={`px-3 py-1.5 text-sm rounded transition-colors ${
                    settings.sex === opt.v ? 'bg-background shadow-sm' : 'text-muted-foreground hover:text-foreground'
                  }`}
                >
                  {opt.l}
                </button>
              ))}
            </div>
          </div>

          <div className="flex items-center gap-2">
            <Label htmlFor="height" className="w-32 shrink-0">Рост, см</Label>
            <Input
              id="height"
              type="number"
              min={120}
              max={230}
              value={settings.heightCm > 0 ? settings.heightCm : ''}
              onChange={(e) => persist({ ...settings, heightCm: parseInt(e.target.value || '0', 10) || 0 } as models.Settings)}
              className="max-w-[140px]"
              placeholder="180"
            />
          </div>

          <div className="flex items-center gap-2">
            <Label htmlFor="birthYear" className="w-32 shrink-0">Год рождения</Label>
            <Input
              id="birthYear"
              type="number"
              min={1900}
              max={currentYear}
              value={settings.birthYear > 0 ? settings.birthYear : ''}
              onChange={(e) => persist({ ...settings, birthYear: parseInt(e.target.value || '0', 10) || 0 } as models.Settings)}
              className="max-w-[140px]"
              placeholder="1990"
            />
            {age > 0 && <span className="text-sm text-muted-foreground">{age} лет</span>}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Тема</CardTitle>
          <CardDescription>Светлая, тёмная или как в системе</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="inline-flex rounded-md border border-input p-1 bg-muted">
            {(['light', 'dark', 'system'] as Theme[]).map((t) => (
              <button
                key={t}
                onClick={() => persist({ ...settings, theme: t } as models.Settings)}
                className={`px-3 py-1.5 text-sm rounded inline-flex items-center gap-1.5 transition-colors ${
                  settings.theme === t ? 'bg-background shadow-sm' : 'text-muted-foreground hover:text-foreground'
                }`}
              >
                {t === 'light' && <Sun className="h-4 w-4" />}
                {t === 'dark' && <Moon className="h-4 w-4" />}
                {t === 'system' && <Monitor className="h-4 w-4" />}
                {t === 'light' ? 'Светлая' : t === 'dark' ? 'Тёмная' : 'Системная'}
              </button>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2"><Footprints className="h-5 w-5" /> Беговая дорожка</CardTitle>
          <CardDescription>Как считается время и калории с дорожки</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="inline-flex rounded-md border border-input p-1 bg-muted">
            {([
              { v: 'auto', l: 'Автоматически', d: 'Сессия записывается по данным с дорожки через Bluetooth' },
              { v: 'manual', l: 'Вручную', d: 'Старт / Стоп нажимаются в приложении самостоятельно' },
            ] as const).map((opt) => {
              const current = (settings.treadmillTrackingMode || 'auto') === opt.v
              return (
                <button
                  key={opt.v}
                  onClick={() => persist({ ...settings, treadmillTrackingMode: opt.v } as models.Settings)}
                  className={`px-3 py-1.5 text-sm rounded transition-colors ${
                    current ? 'bg-background shadow-sm' : 'text-muted-foreground hover:text-foreground'
                  }`}
                  title={opt.d}
                >
                  {opt.l}
                </button>
              )
            })}
          </div>
          <p className="text-xs text-muted-foreground mt-2">
            {(settings.treadmillTrackingMode || 'auto') === 'auto'
              ? 'Сессия записывается по данным с дорожки через Bluetooth. На вкладке «День» — только просмотр истории.'
              : 'На вкладке «День» используется ручной Старт / Стоп. Bluetooth-данные не пишутся в БД.'}
          </p>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2"><Power className="h-5 w-5" /> Запуск и трей</CardTitle>
          <CardDescription>Поведение при старте Windows и при закрытии окна</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center justify-between gap-3">
            <div>
              <Label htmlFor="autostart" className="cursor-pointer">Запускать вместе с Windows</Label>
              <div className="text-sm text-muted-foreground">Приложение свернётся в трей при входе в систему</div>
            </div>
            <Switch
              id="autostart"
              checked={settings.autostart}
              onCheckedChange={(v) => persist({ ...settings, autostart: v } as models.Settings)}
            />
          </div>
          <div className="flex items-center justify-between gap-3">
            <div>
              <Label htmlFor="close-to-tray" className="cursor-pointer">Сворачивать в трей при закрытии</Label>
              <div className="text-sm text-muted-foreground">Кнопка ✕ прячет окно в трей вместо выхода. Полный выход — через меню значка в трее.</div>
            </div>
            <Switch
              id="close-to-tray"
              checked={settings.closeToTray}
              onCheckedChange={(v) => persist({ ...settings, closeToTray: v } as models.Settings)}
            />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2"><Bell className="h-5 w-5" /> Напоминания</CardTitle>
          <CardDescription>Toast в Windows если давно не было замера</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center justify-between">
            <Label htmlFor="reminder-on">Включить</Label>
            <Switch
              id="reminder-on"
              checked={settings.reminderDays > 0}
              onCheckedChange={(v) => persist({ ...settings, reminderDays: v ? (settings.reminderDays || 14) : 0 } as models.Settings)}
            />
          </div>
          {settings.reminderDays > 0 && (
            <div className="flex items-center gap-3">
              <Label htmlFor="reminder-days" className="whitespace-nowrap">Каждые (дней)</Label>
              <Input
                id="reminder-days"
                type="number"
                min={1}
                max={365}
                value={settings.reminderDays}
                onChange={(e) => persist({ ...settings, reminderDays: Math.max(1, parseInt(e.target.value || '14', 10)) } as models.Settings)}
                className="max-w-[120px]"
              />
            </div>
          )}
          <Button variant="outline" onClick={handleTestNotification} disabled={busy === 'notif'}>
            {busy === 'notif' && <Loader2 className="h-4 w-4 animate-spin" />}
            Тестовое уведомление
          </Button>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2"><Cloud className="h-5 w-5" /> Авто-синк через папку (iCloud / Google Drive)</CardTitle>
          <CardDescription>
            iPhone-Shortcut складывает в папку облака JSON-файл с весом, приложение читает их и добавляет замеры.
            <br />
            <span className="text-xs">Формат файла: <code>{'{"weight": 75.3}'}</code>. Можно дополнительно <code>"ts": 1715300000</code> или <code>"date": "2026-05-10T08:30:00Z"</code>; без них берётся время файла. Файлы кладутся в саму папку. После обработки уходят в <code>processed/</code>, ошибки — в <code>failed/</code>. Расширения: <code>.json</code> или <code>.txt</code>.</span>
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center justify-between gap-3">
            <div className="flex-1 min-w-0">
              <div className="text-sm font-medium">Папка для синка</div>
              <div className="text-sm text-muted-foreground truncate">{settings.syncFolder || 'Не выбрана'}</div>
            </div>
            <Button variant="outline" onClick={handlePickSyncFolder} disabled={busy === 'sync-pick'}>
              <FolderOpen className="h-4 w-4" />
              Выбрать
            </Button>
          </div>

          {settings.syncFolder && (
            <div className="flex flex-wrap gap-2">
              <Button variant="outline" size="sm" onClick={() => OpenSyncSubfolder('').catch(() => undefined)}>
                <FolderOpen className="h-4 w-4" />
                Открыть папку
              </Button>
              <Button variant="outline" size="sm" onClick={() => OpenSyncSubfolder('processed').catch(() => undefined)}>
                <FolderOpen className="h-4 w-4" />
                Открыть processed
              </Button>
              <Button variant="ghost" size="sm" onClick={() => OpenSyncSubfolder('failed').catch(() => undefined)}>
                <FolderOpen className="h-4 w-4" />
                Открыть failed
              </Button>
            </div>
          )}

          <div className="flex items-center justify-between gap-3">
            <div>
              <Label htmlFor="sync-on" className="cursor-pointer">Авто-сканирование</Label>
              <div className="text-sm text-muted-foreground">Фоновая горутина проверяет inbox раз в N секунд</div>
            </div>
            <Switch
              id="sync-on"
              checked={settings.syncEnabled}
              onCheckedChange={(v) => persist({ ...settings, syncEnabled: v } as models.Settings)}
              disabled={!settings.syncFolder}
            />
          </div>

          {settings.syncEnabled && (
            <div className="flex items-center gap-3">
              <Label htmlFor="sync-interval" className="whitespace-nowrap">Интервал, сек</Label>
              <Input
                id="sync-interval"
                type="number"
                min={5}
                max={3600}
                value={settings.syncIntervalSeconds || 30}
                onChange={(e) => persist({ ...settings, syncIntervalSeconds: Math.max(5, parseInt(e.target.value || '30', 10)) } as models.Settings)}
                className="max-w-[120px]"
              />
            </div>
          )}

          <div className="text-sm text-muted-foreground">
            Последний скан: {settings.lastFolderSyncAt > 0 ? new Date(settings.lastFolderSyncAt * 1000).toLocaleString('ru-RU') : 'Никогда'}
          </div>

          <Button onClick={handleSyncScanNow} disabled={busy === 'sync-scan' || !settings.syncFolder}>
            {busy === 'sync-scan' ? <Loader2 className="h-4 w-4 animate-spin" /> : <RefreshCw className="h-4 w-4" />}
            Сканировать сейчас
          </Button>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2"><HardDrive className="h-5 w-5" /> Бэкап</CardTitle>
          <CardDescription>Копия БД и фото в выбранную папку</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center justify-between gap-3">
            <div className="flex-1 min-w-0">
              <div className="text-sm font-medium">Папка для бэкапов</div>
              <div className="text-sm text-muted-foreground truncate">{settings.backupDir || 'Не выбрана'}</div>
            </div>
            <Button variant="outline" onClick={handlePickBackupDir} disabled={busy === 'pick'}>
              <FolderOpen className="h-4 w-4" />
              Выбрать
            </Button>
          </div>

          <div className="flex items-center justify-between">
            <Label htmlFor="auto-backup-on">Авто-бэкап</Label>
            <Switch
              id="auto-backup-on"
              checked={settings.autoBackupDays > 0}
              onCheckedChange={(v) => persist({ ...settings, autoBackupDays: v ? (settings.autoBackupDays || 7) : 0 } as models.Settings)}
            />
          </div>
          {settings.autoBackupDays > 0 && (
            <div className="flex items-center gap-3">
              <Label htmlFor="auto-backup-days" className="whitespace-nowrap">Каждые (дней)</Label>
              <Input
                id="auto-backup-days"
                type="number"
                min={1}
                max={365}
                value={settings.autoBackupDays}
                onChange={(e) => persist({ ...settings, autoBackupDays: Math.max(1, parseInt(e.target.value || '7', 10)) } as models.Settings)}
                className="max-w-[120px]"
              />
            </div>
          )}

          <div className="text-sm text-muted-foreground">
            Последний бэкап: {settings.lastBackupAt > 0 ? fmtDate(settings.lastBackupAt) : 'Никогда'}
          </div>

          <Button onClick={handleBackupNow} disabled={busy === 'backup'}>
            {busy === 'backup' && <Loader2 className="h-4 w-4 animate-spin" />}
            Сделать бэкап сейчас
          </Button>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2"><Download className="h-5 w-5" /> Экспорт</CardTitle>
          <CardDescription>Все замеры в CSV (открывается в Excel)</CardDescription>
        </CardHeader>
        <CardContent>
          <Button onClick={handleExport} disabled={busy === 'export'}>
            {busy === 'export' && <Loader2 className="h-4 w-4 animate-spin" />}
            Экспортировать CSV
          </Button>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Данные приложения</CardTitle>
          <CardDescription>База и фото хранятся локально</CardDescription>
        </CardHeader>
        <CardContent className="space-y-2">
          <div className="text-sm text-muted-foreground break-all">{paths?.appDataDir ?? '—'}</div>
          <Button variant="outline" onClick={() => OpenAppDataFolder().catch(() => undefined)}>
            <FolderOpen className="h-4 w-4" />
            Открыть в проводнике
          </Button>
        </CardContent>
      </Card>
    </div>
  )
}
