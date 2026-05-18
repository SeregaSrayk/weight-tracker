import { useMemo } from 'react'
import {
  Area,
  CartesianGrid,
  ComposedChart,
  Line,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { fmtDate, fmtDateShort, fmtDelta, fmtWeight } from '@/lib/format'
import { buildChartData } from '@/lib/stats'
import type { models } from '../../wailsjs/go/models'

type Props = {
  items: models.Measurement[]
  goal: models.Goal | null
}

type TooltipPayload = {
  payload: { date: number; weight: number; avg: number | null; trend: number | null }
}

function CustomTooltip({ active, payload }: { active?: boolean; payload?: TooltipPayload[] }) {
  if (!active || !payload || payload.length === 0) return null
  const p = payload[0].payload
  return (
    <div className="rounded-lg border border-border/60 bg-popover/95 backdrop-blur-sm px-3 py-2 shadow-lg">
      <div className="text-[11px] uppercase tracking-wide text-muted-foreground mb-1">
        {fmtDate(p.date)}
      </div>
      <div className="flex items-baseline gap-2">
        <span className="text-lg font-semibold tabular-nums">{fmtWeight(p.weight)}</span>
      </div>
      <div className="mt-1 grid grid-cols-2 gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
        {p.avg != null && (
          <>
            <span>среднее</span>
            <span className="tabular-nums text-right">{fmtWeight(p.avg)}</span>
          </>
        )}
        {p.trend != null && (
          <>
            <span>тренд</span>
            <span className="tabular-nums text-right">{fmtWeight(p.trend)}</span>
          </>
        )}
      </div>
    </div>
  )
}

export function WeightChart({ items, goal }: Props) {
  const data = useMemo(() => buildChartData(items, 30), [items])

  if (data.length === 0) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>График веса</CardTitle>
          <CardDescription>Добавь хотя бы один замер, чтобы увидеть прогресс</CardDescription>
        </CardHeader>
        <CardContent className="h-72 flex items-center justify-center text-muted-foreground">
          Нет данных
        </CardContent>
      </Card>
    )
  }

  const minW = Math.min(...data.map((d) => d.weight))
  const maxW = Math.max(...data.map((d) => d.weight))
  const padding = Math.max(1, (maxW - minW) * 0.2)
  const yMin = Math.min(minW, goal?.hasGoal ? goal.targetWeight : minW) - padding
  const yMax = maxW + padding

  const first = data[0]
  const last = data[data.length - 1]
  const totalDelta = last.weight - first.weight
  const trending = totalDelta < 0 ? 'down' : totalDelta > 0 ? 'up' : 'flat'

  return (
    <Card className="overflow-hidden">
      <CardHeader>
        <div className="flex items-start justify-between gap-3">
          <div>
            <CardTitle>График веса</CardTitle>
            <CardDescription>
              Точки — замеры, заливка — тренд за период; пунктир — линейный прогноз
            </CardDescription>
          </div>
          {data.length > 1 && (
            <div className="text-right">
              <div
                className={`text-sm font-semibold tabular-nums ${
                  trending === 'down'
                    ? 'text-emerald-500'
                    : trending === 'up'
                    ? 'text-rose-500'
                    : 'text-muted-foreground'
                }`}
              >
                {fmtDelta(totalDelta)}
              </div>
              <div className="text-[11px] text-muted-foreground">за {data.length} замеров</div>
            </div>
          )}
        </div>
      </CardHeader>
      <CardContent className="h-80 px-2">
        <ResponsiveContainer width="100%" height="100%">
          <ComposedChart data={data} margin={{ top: 10, right: 24, bottom: 8, left: 8 }}>
            <defs>
              <linearGradient id="weight-fill" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="hsl(var(--primary))" stopOpacity={0.35} />
                <stop offset="100%" stopColor="hsl(var(--primary))" stopOpacity={0} />
              </linearGradient>
            </defs>
            <CartesianGrid strokeDasharray="3 6" stroke="hsl(var(--border))" strokeOpacity={0.5} vertical={false} />
            <XAxis
              dataKey="date"
              type="number"
              domain={['dataMin', 'dataMax']}
              tickFormatter={(v) => fmtDateShort(v)}
              stroke="hsl(var(--muted-foreground))"
              fontSize={11}
              tickLine={false}
              axisLine={false}
            />
            <YAxis
              domain={[yMin, yMax]}
              tickFormatter={(v) => v.toFixed(0)}
              stroke="hsl(var(--muted-foreground))"
              fontSize={11}
              width={42}
              tickLine={false}
              axisLine={false}
            />
            <Tooltip content={<CustomTooltip />} cursor={{ stroke: 'hsl(var(--muted-foreground))', strokeOpacity: 0.3, strokeWidth: 1 }} />
            {goal?.hasGoal && (
              <ReferenceLine
                y={goal.targetWeight}
                stroke="hsl(var(--primary))"
                strokeDasharray="4 4"
                strokeOpacity={0.5}
                label={{ value: `цель ${goal.targetWeight}`, position: 'right', fill: 'hsl(var(--muted-foreground))', fontSize: 10 }}
              />
            )}
            <Area
              type="monotone"
              dataKey="weight"
              stroke="none"
              fill="url(#weight-fill)"
              isAnimationActive
            />
            <Line
              type="monotone"
              dataKey="trend"
              stroke="hsl(var(--muted-foreground))"
              strokeDasharray="4 6"
              strokeOpacity={0.5}
              strokeWidth={1.5}
              dot={false}
              isAnimationActive={false}
            />
            <Line
              type="monotone"
              dataKey="avg"
              stroke="hsl(var(--primary))"
              strokeOpacity={0.35}
              strokeWidth={6}
              dot={false}
              isAnimationActive={false}
            />
            <Line
              type="monotone"
              dataKey="weight"
              stroke="hsl(var(--primary))"
              strokeWidth={2.5}
              dot={{ r: 3.5, fill: 'hsl(var(--primary))', strokeWidth: 2, stroke: 'hsl(var(--background))' }}
              activeDot={{ r: 6, strokeWidth: 2, stroke: 'hsl(var(--background))' }}
            />
          </ComposedChart>
        </ResponsiveContainer>
      </CardContent>
    </Card>
  )
}
