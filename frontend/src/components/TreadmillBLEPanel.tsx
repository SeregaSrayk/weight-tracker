import { useEffect, useState } from 'react'
import { Activity, Loader2, Search, Radio, CheckCircle2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useToast } from '@/hooks/use-toast'
import {
  TreadmillBLEConnect,
  TreadmillBLEDisconnect,
  TreadmillBLEForget,
  TreadmillBLEScan,
  TreadmillBLESnapshotNow,
} from '../../wailsjs/go/main/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'

type Snapshot = {
  state: string
  deviceAddress: string
  hasData: boolean
  instantSpeed: number
  totalDistance: number
  elapsedSeconds: number
  recording: boolean
  sessionId: number
  sessionSeconds: number
}

type Device = {
  address: string
  name: string
  rssi: number
}

function fmtElapsed(s: number): string {
  if (!s) return '0:00'
  const m = Math.floor(s / 60)
  const sec = s % 60
  return `${m}:${sec.toString().padStart(2, '0')}`
}

function fmtDistance(m: number): string {
  if (m < 1000) return `${m} м`
  return `${(m / 1000).toFixed(2)} км`
}

export function TreadmillBLEPanel() {
  const { toast } = useToast()
  const [snap, setSnap] = useState<Snapshot>({
    state: 'disconnected',
    deviceAddress: '',
    hasData: false,
    instantSpeed: 0,
    totalDistance: 0,
    elapsedSeconds: 0,
    recording: false,
    sessionId: 0,
    sessionSeconds: 0,
  })
  const [busy, setBusy] = useState(false)
  const [scanOpen, setScanOpen] = useState(false)
  const [scanning, setScanning] = useState(false)
  const [devices, setDevices] = useState<Device[]>([])

  useEffect(() => {
    TreadmillBLESnapshotNow().then((s) => setSnap(s as Snapshot)).catch(() => undefined)
    const offState = EventsOn('treadmill:state', (s: Snapshot) => setSnap(s))
    const offData = EventsOn('treadmill:data', (s: Snapshot) => setSnap(s))
    return () => {
      offState()
      offData()
    }
  }, [])

  const connected = snap.state === 'connected' || snap.state === 'controlled'

  async function runScan() {
    setScanning(true)
    setScanOpen(true)
    setDevices([])
    try {
      const ds = (await TreadmillBLEScan()) as Device[]
      setDevices(ds)
      if (ds.length === 0) {
        toast({
          title: 'Дорожки не найдены',
          description: 'Включите дорожку и проверьте Bluetooth на компьютере.',
        })
      }
    } catch (e: any) {
      toast({ title: 'Ошибка сканирования', description: String(e?.message ?? e), variant: 'destructive' })
    } finally {
      setScanning(false)
    }
  }

  async function connectTo(addr: string) {
    if (busy) return
    setBusy(true)
    setScanOpen(false)
    try {
      await TreadmillBLEConnect(addr)
      toast({ title: 'Дорожка подключена' })
    } catch (e: any) {
      toast({ title: 'Не удалось подключиться', description: String(e?.message ?? e), variant: 'destructive' })
    } finally {
      setBusy(false)
    }
  }

  async function disconnect() {
    setBusy(true)
    try {
      await TreadmillBLEDisconnect()
    } finally {
      setBusy(false)
    }
  }

  async function forget() {
    setBusy(true)
    try {
      await TreadmillBLEForget()
    } finally {
      setBusy(false)
    }
  }

  const statusBadge = (
    <span
      className={`text-xs font-medium px-2.5 py-1 rounded-full ${
        connected
          ? 'bg-emerald-500/10 text-emerald-500 border border-emerald-500/20'
          : snap.state === 'connecting' || snap.state === 'scanning'
          ? 'bg-amber-500/10 text-amber-500 border border-amber-500/20'
          : 'bg-muted text-muted-foreground border border-border/40'
      }`}
    >
      {connected
        ? 'Подключена'
        : snap.state === 'connecting'
        ? 'Подключение…'
        : snap.state === 'scanning'
        ? 'Поиск…'
        : 'Не подключена'}
    </span>
  )

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center justify-between">
          <span className="flex items-center gap-2">
            <Activity className="h-5 w-5 text-violet-500" />
            Беговая дорожка
          </span>
          {statusBadge}
        </CardTitle>
      </CardHeader>
      <CardContent className="space-y-6">
        {!connected ? (
          <div className="space-y-3">
            {snap.deviceAddress ? (
              <>
                <p className="text-sm text-muted-foreground">
                  Сохранённая дорожка:{' '}
                  <code className="text-xs px-1.5 py-0.5 rounded bg-muted/60">{snap.deviceAddress}</code>
                </p>
                <div className="flex flex-wrap gap-2">
                  <Button onClick={() => connectTo(snap.deviceAddress)} disabled={busy}>
                    {busy ? <Loader2 className="h-4 w-4 animate-spin mr-1.5" /> : null}
                    Подключиться
                  </Button>
                  <Button variant="outline" onClick={runScan} disabled={busy}>
                    <Search className="h-4 w-4 mr-1.5" />
                    Найти другую
                  </Button>
                  <Button variant="ghost" onClick={forget} disabled={busy}>
                    Забыть устройство
                  </Button>
                </div>
              </>
            ) : (
              <>
                <p className="text-sm text-muted-foreground">
                  Подключитесь к дорожке по Bluetooth — приложение автоматически запишет тренировку,
                  как только вы запустите её с консоли. Управление с компьютера эта модель не поддерживает.
                </p>
                <Button onClick={runScan} disabled={busy}>
                  <Search className="h-4 w-4 mr-1.5" />
                  Найти дорожку
                </Button>
              </>
            )}
          </div>
        ) : (
          <>
            {snap.recording ? (
              <div className="flex items-center gap-3 rounded-lg border border-rose-500/30 bg-rose-500/5 px-4 py-3">
                <span className="relative flex h-2.5 w-2.5">
                  <span className="absolute inline-flex h-full w-full rounded-full bg-rose-500 opacity-60 animate-ping"></span>
                  <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-rose-500"></span>
                </span>
                <div className="flex-1">
                  <div className="text-sm font-medium">Идёт запись тренировки</div>
                  <div className="text-xs text-muted-foreground">
                    Сессия #{snap.sessionId} · {fmtElapsed(snap.sessionSeconds)}
                  </div>
                </div>
                <Radio className="h-5 w-5 text-rose-500" />
              </div>
            ) : (
              <div className="flex items-center gap-3 rounded-lg border border-border/60 bg-muted/30 px-4 py-3">
                <CheckCircle2 className="h-5 w-5 text-emerald-500" />
                <div className="flex-1">
                  <div className="text-sm font-medium">Готов к записи</div>
                  <div className="text-xs text-muted-foreground">
                    Запустите дорожку с консоли — приложение само сохранит тренировку
                  </div>
                </div>
              </div>
            )}

            <div className="grid grid-cols-3 gap-3">
              <Stat label="Скорость" value={`${snap.instantSpeed.toFixed(1)} км/ч`} />
              <Stat label="Время на дорожке" value={fmtElapsed(snap.elapsedSeconds)} />
              <Stat label="Дистанция" value={fmtDistance(snap.totalDistance)} />
            </div>

            <div className="flex justify-end">
              <Button variant="ghost" size="sm" onClick={disconnect} disabled={busy}>
                Отключить
              </Button>
            </div>
          </>
        )}
      </CardContent>

      <Dialog open={scanOpen} onOpenChange={setScanOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Найденные дорожки</DialogTitle>
          </DialogHeader>
          {scanning ? (
            <div className="grid place-items-center py-10">
              <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
            </div>
          ) : devices.length === 0 ? (
            <div className="py-4 space-y-3">
              <p className="text-sm text-muted-foreground">
                Ничего не найдено. Убедитесь, что дорожка включена.
              </p>
              <Button variant="outline" onClick={runScan} className="w-full">
                <Search className="h-4 w-4 mr-1.5" />
                Повторить поиск
              </Button>
            </div>
          ) : (
            <ul className="space-y-2">
              {devices.map((d) => (
                <li key={d.address}>
                  <button
                    onClick={() => connectTo(d.address)}
                    disabled={busy}
                    className="w-full text-left rounded-lg border border-border bg-card p-3 hover:bg-accent hover:text-accent-foreground transition-colors disabled:opacity-50"
                  >
                    <div className="font-medium">{d.name || '(без имени)'}</div>
                    <div className="text-xs text-muted-foreground flex justify-between mt-1">
                      <code>{d.address}</code>
                      <span>{d.rssi} dBm</span>
                    </div>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </DialogContent>
      </Dialog>
    </Card>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-lg border border-border/60 bg-muted/30 p-3">
      <div className="text-xs text-muted-foreground">{label}</div>
      <div className="font-semibold tabular-nums mt-0.5">{value}</div>
    </div>
  )
}
