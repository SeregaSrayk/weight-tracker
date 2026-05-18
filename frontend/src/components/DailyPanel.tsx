import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Flame, Footprints, Gauge, Play, Square, Trash2, Plus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { DatePicker } from '@/components/ui/date-picker'
import { useConfirm } from '@/hooks/use-confirm'
import { useToast } from '@/hooks/use-toast'
import {
  bmrMifflin,
  caloriesFromTreadmill,
  estimateBodyFatKg,
  fatDeltaGrams,
  fmtFatGrams,
  fmtKcal,
  nonFatKcal,
} from '@/lib/calories'
import { dateFromUnix, fmtDate, todayUnix, unixFromDate } from '@/lib/format'
import {
  DeleteTreadmillSession,
  GetActiveTreadmillSession,
  GetDailyLog,
  ListMeasurements,
  ListTreadmillSessions,
  SetCalories,
  StartTreadmill,
  StopTreadmill,
  UpdateTreadmillSpeed,
} from '../../wailsjs/go/main/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import type { models } from '../../wailsjs/go/models'

function fmtSeconds(total: number): string {
  if (total < 0) total = 0
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  if (h > 0) return `${h}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`
  return `${m}:${String(s).padStart(2, '0')}`
}

function fmtTime(unix: number): string {
  const d = new Date(unix * 1000)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

type Props = {
  settings: models.Settings
}

const SPEED_STORAGE_KEY = 'weight-tracker.lastSpeedKmh'
const DEFAULT_SPEED = 5.0

export function DailyPanel({ settings }: Props) {
  const { toast } = useToast()
  const confirm = useConfirm()
  const manualMode = (settings.treadmillTrackingMode || 'auto') === 'manual'
  const [date, setDate] = useState<number>(() => todayUnix())
  const [log, setLog] = useState<models.DailyLog | null>(null)
  const [sessions, setSessions] = useState<models.TreadmillSession[]>([])
  const [active, setActive] = useState<models.TreadmillSession | null>(null)
  const [now, setNow] = useState<number>(() => Math.floor(Date.now() / 1000))
  const [caloriesInput, setCaloriesInput] = useState<string>('')
  const [savingCalories, setSavingCalories] = useState(false)
  const [latestWeight, setLatestWeight] = useState<number | null>(null)
  const [speedInput, setSpeedInput] = useState<string>(() => {
    const saved = localStorage.getItem(SPEED_STORAGE_KEY)
    return saved ?? String(DEFAULT_SPEED)
  })
  const caloriesTimer = useRef<number | null>(null)
  const speedTimer = useRef<number | null>(null)

  const isToday = date === todayUnix()

  const speedNum = useMemo(() => {
    const v = parseFloat(speedInput.replace(',', '.'))
    return isFinite(v) && v > 0 ? v : 0
  }, [speedInput])

  const reload = useCallback(async () => {
    const [dl, ss, act, ms] = await Promise.all([
      GetDailyLog(date),
      ListTreadmillSessions(date),
      GetActiveTreadmillSession(),
      ListMeasurements(),
    ])
    setLog(dl)
    setSessions(ss)
    const live = act && act.id ? act : null
    setActive(live)
    setCaloriesInput(dl.calories > 0 ? String(dl.calories) : '')
    if (ms.length > 0) {
      const sorted = [...ms].sort((a, b) => a.date - b.date)
      setLatestWeight(sorted[sorted.length - 1].weight)
    } else {
      setLatestWeight(null)
    }
  }, [date])

  useEffect(() => {
    void reload()
  }, [reload])

  // Auto-record from BLE creates/updates/closes sessions outside this
  // component — refresh whenever the backend tells us "treadmill_sessions
  // changed".
  useEffect(() => {
    return EventsOn('measurements:changed', () => {
      void reload()
    })
  }, [reload])

  useEffect(() => {
    if (!active) return
    const id = window.setInterval(() => {
      setNow(Math.floor(Date.now() / 1000))
    }, 1000)
    return () => window.clearInterval(id)
  }, [active])

  const treadmillTotalSec = useMemo(() => {
    let base = log?.treadmillSeconds ?? 0
    if (active && active.date === date) {
      base += Math.max(0, now - active.startAt)
    }
    return base
  }, [log, active, date, now])

  const activeElapsed = active ? Math.max(0, now - active.startAt) : 0

  const dayBurnedKcal = useMemo(() => {
    let total = 0
    for (const s of sessions) {
      const sec = s.active ? activeElapsed : s.seconds
      // In manual mode the active session's speed in DB lags behind the
      // user's input (debounced); use the live speedNum so the burn rate
      // updates as soon as the user types a new speed.
      const speed = s.active && manualMode ? speedNum : s.speedKmh
      total += caloriesFromTreadmill(speed, sec, latestWeight)
    }
    return total
  }, [sessions, activeElapsed, latestWeight, manualMode, speedNum])

  const liveBurnRate = useMemo(() => {
    return caloriesFromTreadmill(speedNum, 60, latestWeight)
  }, [speedNum, latestWeight])

  const age = settings.birthYear > 0 ? new Date().getFullYear() - settings.birthYear : 0
  const bmr = useMemo(
    () => bmrMifflin(settings.sex, latestWeight, settings.heightCm, age),
    [settings.sex, settings.heightCm, age, latestWeight],
  )
  const profileReady = bmr > 0
  const totalExpenditure = bmr + dayBurnedKcal // расход = BMR + дорожка
  const consumedNum = caloriesInput === '' ? 0 : Number(caloriesInput)
  const balance = profileReady ? consumedNum - totalExpenditure : 0 // <0 дефицит, >0 профицит
  const fatKg = useMemo(
    () => estimateBodyFatKg(settings.sex, latestWeight, settings.heightCm, age),
    [settings.sex, settings.heightCm, age, latestWeight],
  )
  const fatGrams = profileReady ? fatDeltaGrams(balance, fatKg) : 0
  const overflowKcal = profileReady ? nonFatKcal(balance, fatKg) : 0

  async function handleStart() {
    try {
      const s = await StartTreadmill(speedNum)
      setActive(s)
      setNow(Math.floor(Date.now() / 1000))
      localStorage.setItem(SPEED_STORAGE_KEY, String(speedNum))
      toast({ title: 'Дорожка пошла', description: `${speedNum.toFixed(1)} км/ч` })
      await reload()
    } catch (e: any) {
      toast({ title: 'Не удалось запустить', description: e?.message ?? String(e), variant: 'destructive' })
    }
  }

  function handleSpeedChange(raw: string) {
    const cleaned = raw.replace(/[^0-9.,]/g, '')
    setSpeedInput(cleaned)
    const v = parseFloat(cleaned.replace(',', '.'))
    if (isFinite(v) && v > 0) {
      localStorage.setItem(SPEED_STORAGE_KEY, String(v))
    }
    if (!active) return
    if (speedTimer.current) window.clearTimeout(speedTimer.current)
    speedTimer.current = window.setTimeout(async () => {
      if (!isFinite(v) || v < 0) return
      try {
        await UpdateTreadmillSpeed(active.id, v)
        setActive({ ...active, speedKmh: v })
      } catch (e: any) {
        toast({ title: 'Не удалось сохранить скорость', description: e?.message ?? String(e), variant: 'destructive' })
      }
    }, 350)
  }

  async function handleStop() {
    try {
      const s = await StopTreadmill()
      setActive(null)
      toast({ title: 'Сессия записана', description: fmtSeconds(s.seconds) })
      await reload()
    } catch (e: any) {
      toast({ title: 'Не удалось остановить', description: e?.message ?? String(e), variant: 'destructive' })
    }
  }

  async function handleDeleteSession(s: models.TreadmillSession) {
    const ok = await confirm({
      title: 'Удалить сессию дорожки?',
      description: `${fmtTime(s.startAt)}–${s.endAt ? fmtTime(s.endAt) : '…'} · ${fmtSeconds(s.seconds)}`,
      confirmLabel: 'Удалить',
      destructive: true,
    })
    if (!ok) return
    try {
      await DeleteTreadmillSession(s.id)
      await reload()
    } catch (e: any) {
      toast({ title: 'Не удалось удалить', description: e?.message ?? String(e), variant: 'destructive' })
    }
  }

  function persistCalories(value: number) {
    if (caloriesTimer.current) window.clearTimeout(caloriesTimer.current)
    setSavingCalories(true)
    caloriesTimer.current = window.setTimeout(async () => {
      try {
        await SetCalories(date, value)
        await reload()
      } catch (e: any) {
        toast({ title: 'Не удалось сохранить', description: e?.message ?? String(e), variant: 'destructive' })
      } finally {
        setSavingCalories(false)
      }
    }, 350)
  }

  function handleCaloriesChange(raw: string) {
    const cleaned = raw.replace(/[^\d]/g, '')
    setCaloriesInput(cleaned)
    persistCalories(cleaned === '' ? 0 : Number(cleaned))
  }

  function bumpCalories(delta: number) {
    const current = caloriesInput === '' ? 0 : Number(caloriesInput)
    const next = Math.max(0, current + delta)
    setCaloriesInput(String(next))
    persistCalories(next)
  }

  function resetCalories() {
    setCaloriesInput('')
    persistCalories(0)
  }

  const showActiveOtherDay = active && active.date !== date

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center gap-3">
        <DatePicker
          value={dateFromUnix(date)}
          onChange={(d) => d && setDate(unixFromDate(d))}
          className="w-[220px]"
        />
        <Button variant="outline" size="sm" onClick={() => setDate(todayUnix())} disabled={isToday}>
          Сегодня
        </Button>
        <span className="text-sm text-muted-foreground">{fmtDate(date)}</span>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Footprints className="h-5 w-5 text-primary" />
              Беговая дорожка
            </CardTitle>
            <CardDescription>
              {manualMode
                ? active && active.date === date
                  ? 'Идёт сессия — нажми «Стоп», когда закончишь'
                  : isToday
                  ? 'Нажми «Старт» перед заходом на дорожку'
                  : `Сессии за ${fmtDate(date)}`
                : active && active.date === date
                ? 'Идёт автозапись через Bluetooth'
                : isToday
                ? 'Запустите дорожку — приложение запишет тренировку само'
                : `Сессии за ${fmtDate(date)}`}
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div
              className={`relative rounded-xl border p-6 text-center transition-all ${
                active && active.date === date
                  ? 'border-primary/40 bg-gradient-to-b from-primary/5 to-transparent glow-primary'
                  : 'border-border bg-muted/30'
              }`}
            >
              {active && active.date === date && (
                <div className="absolute top-3 right-3 flex items-center gap-1.5 text-[10px] uppercase tracking-wider text-primary font-semibold">
                  <span className="relative flex h-2 w-2">
                    <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-primary opacity-75"></span>
                    <span className="relative inline-flex h-2 w-2 rounded-full bg-primary"></span>
                  </span>
                  идёт
                </div>
              )}
              <div
                className={`text-6xl font-mono font-bold tabular-nums tracking-tight ${
                  active && active.date === date ? 'timer-active' : 'timer-big'
                }`}
              >
                {fmtSeconds(treadmillTotalSec)}
              </div>
              <div className="mt-3 flex items-center justify-center gap-3 text-sm text-muted-foreground">
                <span>
                  {active && active.date === date
                    ? `+${fmtSeconds(activeElapsed)} к итогу`
                    : `всего за ${fmtDate(date)}`}
                </span>
                <span className="opacity-50">·</span>
                <span className="text-orange-500 tabular-nums font-medium">{fmtKcal(dayBurnedKcal)}</span>
              </div>
            </div>

            {manualMode && (
              <>
                <div className="flex items-end gap-2">
                  <div className="flex-1 space-y-1">
                    <label className="text-xs text-muted-foreground flex items-center gap-1">
                      <Gauge className="h-3.5 w-3.5" />
                      Скорость, км/ч
                    </label>
                    <Input
                      type="text"
                      inputMode="decimal"
                      value={speedInput}
                      onChange={(e) => handleSpeedChange(e.target.value)}
                      placeholder="5.0"
                    />
                  </div>
                  <div className="grid grid-cols-3 gap-1">
                    {[3, 5, 6].map((v) => (
                      <Button
                        key={v}
                        type="button"
                        size="sm"
                        variant="outline"
                        className="px-2"
                        onClick={() => handleSpeedChange(String(v))}
                      >
                        {v}
                      </Button>
                    ))}
                  </div>
                </div>

                {active && active.date === date && latestWeight && speedNum > 0 && (
                  <div className="text-xs text-muted-foreground text-center">
                    сжигание сейчас: ~{liveBurnRate.toFixed(1)} ккал/мин
                  </div>
                )}

                {active && active.date === date ? (
                  <Button onClick={handleStop} variant="destructive" size="lg" className="w-full">
                    <Square className="h-5 w-5" />
                    Стоп ({fmtSeconds(activeElapsed)})
                  </Button>
                ) : (
                  <Button onClick={handleStart} size="lg" className="w-full" disabled={!isToday || speedNum <= 0}>
                    <Play className="h-5 w-5" />
                    Старт
                  </Button>
                )}

                {active && active.date !== date && (
                  <div className="rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm">
                    Идёт сессия от {fmtDate(active.date)} ({fmtSeconds(activeElapsed)}). Останови её, чтобы запустить новую.
                  </div>
                )}
              </>
            )}

            {!latestWeight && (
              <div className="rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-muted-foreground">
                Добавь хотя бы один замер веса — без него калории с дорожки не считаются
              </div>
            )}

            {sessions.length > 0 ? (
              <div className="space-y-1.5">
                <div className="text-sm font-medium text-muted-foreground">Сессии за день</div>
                <ul className="divide-y rounded-md border">
                  {sessions.map((s) => {
                    const sec = s.active ? activeElapsed : s.seconds
                    const kcal = caloriesFromTreadmill(s.speedKmh, sec, latestWeight)
                    return (
                      <li key={s.id} className="flex items-center gap-3 px-3 py-2 text-sm">
                        <span className="tabular-nums shrink-0">
                          {fmtTime(s.startAt)} – {s.endAt ? fmtTime(s.endAt) : '…'}
                        </span>
                        <span className="text-muted-foreground tabular-nums shrink-0">
                          {fmtSeconds(sec)}
                          {s.active && ' (идёт)'}
                        </span>
                        <span className="text-muted-foreground tabular-nums shrink-0">
                          {s.speedKmh > 0 ? s.speedKmh.toFixed(1) + ' км/ч' : '—'}
                        </span>
                        {s.distanceM > 0 && (
                          <span className="text-muted-foreground tabular-nums shrink-0">
                            {s.distanceM < 1000 ? `${s.distanceM} м` : `${(s.distanceM / 1000).toFixed(2)} км`}
                          </span>
                        )}
                        <span className="ml-auto text-orange-500/80 tabular-nums shrink-0">
                          {fmtKcal(kcal)}
                        </span>
                        {!s.active && (
                          <Button
                            size="icon"
                            variant="ghost"
                            className="h-7 w-7 text-muted-foreground hover:text-destructive shrink-0"
                            onClick={() => handleDeleteSession(s)}
                          >
                            <Trash2 className="h-4 w-4" />
                          </Button>
                        )}
                      </li>
                    )
                  })}
                </ul>
              </div>
            ) : (
              <div className="text-sm text-muted-foreground text-center py-3">
                Сессий за {fmtDate(date)} пока нет
              </div>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Flame className="h-5 w-5 text-orange-500" />
              Калории
            </CardTitle>
            <CardDescription>
              Суммарно за {fmtDate(date)}. Меняй значение или прибавляй приёмы пищи кнопками.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div
              className={`rounded-xl border p-6 transition-colors ${
                profileReady && balance < 0
                  ? 'border-emerald-500/30 bg-gradient-to-b from-emerald-500/5 to-transparent'
                  : profileReady && balance > 0
                  ? 'border-rose-500/30 bg-gradient-to-b from-rose-500/5 to-transparent'
                  : 'border-border bg-muted/30'
              }`}
            >
              {profileReady ? (
                <>
                  <div className="text-center">
                    <div
                      className={`text-6xl font-mono font-bold tabular-nums tracking-tight ${
                        balance < 0 ? 'text-emerald-500' : balance > 0 ? 'text-rose-500' : 'timer-big'
                      }`}
                    >
                      {balance < 0 ? '−' : balance > 0 ? '+' : ''}
                      {Math.abs(Math.round(balance))}
                    </div>
                    <div className="mt-1 text-sm text-muted-foreground">
                      {balance < 0 ? 'дефицит' : balance > 0 ? 'профицит' : 'нейтрально'} ккал
                      {savingCalories && <span className="opacity-60"> · сохранение…</span>}
                    </div>
                  </div>
                  <div className="mt-4 grid grid-cols-2 sm:grid-cols-4 gap-2 text-center text-xs">
                    <div className="rounded border bg-background/50 px-2 py-2">
                      <div className="text-muted-foreground">Съел</div>
                      <div className="text-base font-semibold tabular-nums">{consumedNum}</div>
                    </div>
                    <div className="rounded border bg-background/50 px-2 py-2">
                      <div className="text-muted-foreground">BMR</div>
                      <div className="text-base font-semibold tabular-nums text-rose-400">
                        −{Math.round(bmr)}
                      </div>
                    </div>
                    <div className="rounded border bg-background/50 px-2 py-2">
                      <div className="text-muted-foreground">Дорожка</div>
                      <div className="text-base font-semibold tabular-nums text-orange-500">
                        −{Math.round(dayBurnedKcal)}
                      </div>
                    </div>
                    <div className="rounded border bg-background/50 px-2 py-2">
                      <div className="text-muted-foreground">Жир</div>
                      <div
                        className={`text-base font-semibold tabular-nums ${
                          balance < 0 ? 'text-emerald-500' : balance > 0 ? 'text-rose-500' : ''
                        }`}
                      >
                        {fmtFatGrams(fatGrams)}
                      </div>
                    </div>
                  </div>
                  {overflowKcal > 0 && (
                    <div className="mt-3 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-[11px] text-muted-foreground">
                      {balance < 0
                        ? `Дефицит превышает физический предел отдачи жира (~31 ккал/кг жировой ткани в сутки). Из жира уйдёт максимум, остальное (~${Math.round(
                            overflowKcal,
                          )} ккал) — гликоген, вода и мышцы.`
                        : `Профицит превышает физический предел отложения жира за сутки. В жир уйдёт максимум, остальное (~${Math.round(
                            overflowKcal,
                          )} ккал) — повышенный термогенез, гликоген и временное наполнение водой.`}
                    </div>
                  )}
                  <div className="mt-2 text-center text-[11px] text-muted-foreground">
                    Расход = BMR + дорожка · оценка жира ~{Math.round(fatKg)}&nbsp;кг
                  </div>
                </>
              ) : (
                <>
                  <div className="text-center">
                    <div className="text-5xl font-mono font-semibold tabular-nums tracking-tight">
                      {Math.round(Math.max(0, consumedNum - dayBurnedKcal))}
                    </div>
                    <div className="mt-1 text-sm text-muted-foreground">
                      чистые ккал {savingCalories && <span className="opacity-60">· сохранение…</span>}
                    </div>
                  </div>
                  <div className="mt-4 grid grid-cols-3 gap-2 text-center text-xs">
                    <div className="rounded border bg-background/50 px-2 py-2">
                      <div className="text-muted-foreground">Съел</div>
                      <div className="text-base font-semibold tabular-nums">{consumedNum}</div>
                    </div>
                    <div className="rounded border bg-background/50 px-2 py-2">
                      <div className="text-muted-foreground">Сжёг</div>
                      <div className="text-base font-semibold tabular-nums text-orange-500">
                        −{Math.round(dayBurnedKcal)}
                      </div>
                    </div>
                    <div className="rounded border bg-background/50 px-2 py-2">
                      <div className="text-muted-foreground">Чистые</div>
                      <div className="text-base font-semibold tabular-nums">
                        {Math.round(Math.max(0, consumedNum - dayBurnedKcal))}
                      </div>
                    </div>
                  </div>
                  <div className="mt-3 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-muted-foreground">
                    Заполни профиль (пол, рост, год рождения, вес) в Настройках — покажу дефицит/профицит за день
                  </div>
                </>
              )}
            </div>

            <div className="flex items-center gap-2">
              <Input
                type="text"
                inputMode="numeric"
                value={caloriesInput}
                onChange={(e) => handleCaloriesChange(e.target.value)}
                placeholder="Например, 1850"
              />
              <Button variant="outline" onClick={resetCalories} disabled={caloriesInput === ''}>
                Сброс
              </Button>
            </div>

            <div className="grid grid-cols-4 gap-2">
              {[100, 250, 500, 700].map((v) => (
                <Button key={v} variant="secondary" onClick={() => bumpCalories(v)}>
                  <Plus className="h-3.5 w-3.5" />
                  {v}
                </Button>
              ))}
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  )
}
