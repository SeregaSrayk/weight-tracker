import { useEffect, useMemo, useState } from 'react'
import {
  Area,
  Bar,
  BarChart,
  CartesianGrid,
  ComposedChart,
  Legend,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { bmrMifflin, caloriesFromTreadmill } from '@/lib/calories'
import { fmtDate, fmtDateShort, todayUnix } from '@/lib/format'
import {
  ListDailyLogs,
  ListMeasurements,
  ListTreadmillSessionsRange,
} from '../../wailsjs/go/main/App'
import type { models } from '../../wailsjs/go/models'

const DAY = 86400

type Point = {
  date: number
  consumed: number
  burned: number
  balance: number | null
  minutes: number
}

function weightAtDate(measurements: models.Measurement[], date: number): number | null {
  if (measurements.length === 0) return null
  const sorted = [...measurements].sort((a, b) => a.date - b.date)
  let last: number | null = null
  for (const m of sorted) {
    if (m.date <= date) last = m.weight
    else break
  }
  return last ?? sorted[0].weight
}

function buildSeries(
  logs: models.DailyLog[],
  sessions: models.TreadmillSession[],
  measurements: models.Measurement[],
  settings: models.Settings,
  days = 30,
): Point[] {
  const today = todayUnix()
  const byDate = new Map<number, models.DailyLog>()
  for (const l of logs) byDate.set(l.date, l)

  const burnedByDate = new Map<number, number>()
  for (const s of sessions) {
    const w = weightAtDate(measurements, s.date)
    const kcal = caloriesFromTreadmill(s.speedKmh, s.seconds, w)
    burnedByDate.set(s.date, (burnedByDate.get(s.date) ?? 0) + kcal)
  }

  const profileReady = settings.heightCm > 0 && settings.birthYear > 0 && (settings.sex === 'male' || settings.sex === 'female')

  const out: Point[] = []
  for (let i = days - 1; i >= 0; i--) {
    const d = today - i * DAY
    const l = byDate.get(d)
    const consumed = l?.calories ?? 0
    const burned = Math.round(burnedByDate.get(d) ?? 0)

    let balance: number | null = null
    if (profileReady) {
      const w = weightAtDate(measurements, d)
      const ageOnDay = new Date(d * 1000).getFullYear() - settings.birthYear
      const bmr = bmrMifflin(settings.sex, w, settings.heightCm, ageOnDay)
      if (bmr > 0 && (consumed > 0 || burned > 0)) {
        balance = Math.round(consumed - bmr - burned)
      }
    }

    out.push({
      date: d,
      consumed,
      burned,
      balance,
      minutes: l ? Math.round(l.treadmillSeconds / 60) : 0,
    })
  }
  return out
}

type Props = {
  settings: models.Settings
  refreshKey?: number
}

export function DailyCharts({ settings, refreshKey = 0 }: Props) {
  const [logs, setLogs] = useState<models.DailyLog[]>([])
  const [sessions, setSessions] = useState<models.TreadmillSession[]>([])
  const [measurements, setMeasurements] = useState<models.Measurement[]>([])

  useEffect(() => {
    const today = todayUnix()
    const from = today - 29 * DAY
    Promise.all([
      ListDailyLogs(from, today),
      ListTreadmillSessionsRange(from, today),
      ListMeasurements(),
    ])
      .then(([dl, ts, ms]) => {
        setLogs(dl)
        setSessions(ts)
        setMeasurements(ms)
      })
      .catch(() => {
        setLogs([])
        setSessions([])
        setMeasurements([])
      })
  }, [refreshKey])

  const data = useMemo(
    () => buildSeries(logs, sessions, measurements, settings, 30),
    [logs, sessions, measurements, settings],
  )
  const hasAny = data.some((d) => d.consumed > 0 || d.burned > 0 || d.minutes > 0)
  const hasBalance = data.some((d) => d.balance !== null)

  if (!hasAny) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>Калории и ходьба</CardTitle>
          <CardDescription>Запиши первые данные на вкладке «День» — здесь появятся графики</CardDescription>
        </CardHeader>
        <CardContent className="h-48 flex items-center justify-center text-muted-foreground">
          Нет данных
        </CardContent>
      </Card>
    )
  }

  return (
    <div className="grid gap-6 md:grid-cols-2">
      <Card className="overflow-hidden">
        <CardHeader>
          <CardTitle>Калории</CardTitle>
          <CardDescription>
            Съел и сожжённое на дорожке.{' '}
            {hasBalance
              ? 'Зелёная линия — разница «съел − потратил»: ниже нуля = худеешь.'
              : 'Заполни профиль в Настройках, чтобы появилась линия разницы.'}
          </CardDescription>
        </CardHeader>
        <CardContent className="h-72 px-2">
          <ResponsiveContainer width="100%" height="100%">
            <ComposedChart data={data} margin={{ top: 10, right: 16, bottom: 0, left: 0 }}>
              <defs>
                <linearGradient id="kcal-eaten" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="hsl(var(--primary))" stopOpacity={0.95} />
                  <stop offset="100%" stopColor="hsl(var(--primary))" stopOpacity={0.55} />
                </linearGradient>
                <linearGradient id="kcal-burned" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="rgb(249 115 22)" stopOpacity={0.95} />
                  <stop offset="100%" stopColor="rgb(249 115 22)" stopOpacity={0.55} />
                </linearGradient>
                <linearGradient id="balance-fill" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="rgb(16 185 129)" stopOpacity={0.4} />
                  <stop offset="100%" stopColor="rgb(16 185 129)" stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid strokeDasharray="3 6" stroke="hsl(var(--border))" strokeOpacity={0.5} vertical={false} />
              <XAxis
                dataKey="date"
                tickFormatter={(v) => fmtDateShort(v)}
                stroke="hsl(var(--muted-foreground))"
                fontSize={11}
                interval="preserveStartEnd"
                tickLine={false}
                axisLine={false}
              />
              <YAxis stroke="hsl(var(--muted-foreground))" fontSize={11} width={48} tickLine={false} axisLine={false} />
              <Tooltip content={<CaloriesTooltip />} cursor={{ fill: 'hsl(var(--muted))', fillOpacity: 0.3 }} />
              <Legend wrapperStyle={{ fontSize: 11, paddingTop: 4 }} iconType="circle" />
              {hasBalance && (
                <ReferenceLine y={0} stroke="hsl(var(--muted-foreground))" strokeOpacity={0.5} strokeDasharray="3 3" />
              )}
              <Bar dataKey="consumed" name="Съел" fill="url(#kcal-eaten)" radius={[4, 4, 0, 0]} maxBarSize={14} />
              <Bar dataKey="burned" name="Дорожка" fill="url(#kcal-burned)" radius={[4, 4, 0, 0]} maxBarSize={14} />
              {hasBalance && (
                <Area
                  type="monotone"
                  dataKey="balance"
                  name="Разница"
                  stroke="rgb(16 185 129)"
                  strokeWidth={2.5}
                  fill="url(#balance-fill)"
                  dot={{ r: 2.5, fill: 'rgb(16 185 129)', strokeWidth: 0 }}
                  activeDot={{ r: 5, strokeWidth: 2, stroke: 'hsl(var(--background))' }}
                  connectNulls
                />
              )}
            </ComposedChart>
          </ResponsiveContainer>
        </CardContent>
      </Card>

      <Card className="overflow-hidden">
        <CardHeader>
          <CardTitle>Дорожка</CardTitle>
          <CardDescription>Минуты ходьбы по дням</CardDescription>
        </CardHeader>
        <CardContent className="h-72 px-2">
          <ResponsiveContainer width="100%" height="100%">
            <BarChart data={data} margin={{ top: 10, right: 16, bottom: 0, left: 0 }}>
              <defs>
                <linearGradient id="treadmill-fill" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="rgb(249 115 22)" stopOpacity={0.95} />
                  <stop offset="100%" stopColor="rgb(249 115 22)" stopOpacity={0.45} />
                </linearGradient>
              </defs>
              <CartesianGrid strokeDasharray="3 6" stroke="hsl(var(--border))" strokeOpacity={0.5} vertical={false} />
              <XAxis
                dataKey="date"
                tickFormatter={(v) => fmtDateShort(v)}
                stroke="hsl(var(--muted-foreground))"
                fontSize={11}
                interval="preserveStartEnd"
                tickLine={false}
                axisLine={false}
              />
              <YAxis stroke="hsl(var(--muted-foreground))" fontSize={11} width={36} tickLine={false} axisLine={false} />
              <Tooltip content={<MinutesTooltip />} cursor={{ fill: 'hsl(var(--muted))', fillOpacity: 0.3 }} />
              <Bar dataKey="minutes" fill="url(#treadmill-fill)" radius={[4, 4, 0, 0]} maxBarSize={20} />
            </BarChart>
          </ResponsiveContainer>
        </CardContent>
      </Card>
    </div>
  )
}

type ToolPayload = { value: number; name: string; payload: Point }

function CaloriesTooltip({ active, payload }: { active?: boolean; payload?: ToolPayload[] }) {
  if (!active || !payload || payload.length === 0) return null
  const p = payload[0].payload
  return (
    <div className="rounded-lg border border-border/60 bg-popover/95 backdrop-blur-sm px-3 py-2 shadow-lg text-xs">
      <div className="text-[11px] uppercase tracking-wide text-muted-foreground mb-1.5">{fmtDate(p.date)}</div>
      <div className="grid grid-cols-2 gap-x-3 gap-y-0.5">
        <span className="text-muted-foreground">Съел</span>
        <span className="tabular-nums text-right font-medium">{p.consumed} ккал</span>
        {p.burned > 0 && (
          <>
            <span className="text-muted-foreground">Дорожка</span>
            <span className="tabular-nums text-right font-medium text-orange-500">{p.burned} ккал</span>
          </>
        )}
        {p.balance !== null && (
          <>
            <span className="text-muted-foreground">Разница</span>
            <span
              className={`tabular-nums text-right font-medium ${
                p.balance < 0 ? 'text-emerald-500' : p.balance > 0 ? 'text-rose-500' : ''
              }`}
            >
              {p.balance > 0 ? '+' : p.balance < 0 ? '−' : ''}
              {Math.abs(p.balance)} ккал
            </span>
          </>
        )}
      </div>
    </div>
  )
}

function MinutesTooltip({ active, payload }: { active?: boolean; payload?: ToolPayload[] }) {
  if (!active || !payload || payload.length === 0) return null
  const p = payload[0].payload
  return (
    <div className="rounded-lg border border-border/60 bg-popover/95 backdrop-blur-sm px-3 py-2 shadow-lg text-xs">
      <div className="text-[11px] uppercase tracking-wide text-muted-foreground mb-1">{fmtDate(p.date)}</div>
      <div className="flex items-baseline gap-2">
        <span className="text-base font-semibold tabular-nums">{p.minutes}</span>
        <span className="text-muted-foreground">мин</span>
      </div>
    </div>
  )
}
