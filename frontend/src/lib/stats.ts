import type { models } from '../../wailsjs/go/models'

const DAY = 86400

export type ChartPoint = {
  date: number
  weight: number
  avg: number | null
  trend: number | null
}

export function buildChartData(items: models.Measurement[], windowDays = 30): ChartPoint[] {
  if (items.length === 0) return []
  const sorted = [...items].sort((a, b) => a.date - b.date)
  const trend = linearTrend(sorted.map((m) => ({ x: m.date, y: m.weight })))
  return sorted.map((m, i) => {
    const cutoff = m.date - windowDays * DAY
    const window = sorted.filter((p, j) => j <= i && p.date >= cutoff)
    const avg = window.length > 0 ? window.reduce((s, p) => s + p.weight, 0) / window.length : null
    const trendY = trend ? trend.slope * m.date + trend.intercept : null
    return { date: m.date, weight: m.weight, avg, trend: trendY }
  })
}

export function linearTrend(points: { x: number; y: number }[]) {
  if (points.length < 2) return null
  const n = points.length
  const sx = points.reduce((s, p) => s + p.x, 0)
  const sy = points.reduce((s, p) => s + p.y, 0)
  const sxx = points.reduce((s, p) => s + p.x * p.x, 0)
  const sxy = points.reduce((s, p) => s + p.x * p.y, 0)
  const denom = n * sxx - sx * sx
  if (denom === 0) return null
  const slope = (n * sxy - sx * sy) / denom
  const intercept = (sy - slope * sx) / n
  return { slope, intercept }
}

export function projectETA(items: models.Measurement[], targetWeight: number): { etaDate: number | null; weeklyChange: number | null } {
  if (items.length < 2) return { etaDate: null, weeklyChange: null }
  const sorted = [...items].sort((a, b) => a.date - b.date)
  const recent = sorted.slice(-Math.min(sorted.length, 20))
  const t = linearTrend(recent.map((m) => ({ x: m.date, y: m.weight })))
  if (!t || t.slope === 0) return { etaDate: null, weeklyChange: null }
  const last = recent[recent.length - 1]
  const movingTowards = (targetWeight < last.weight && t.slope < 0) || (targetWeight > last.weight && t.slope > 0)
  const weeklyChange = t.slope * 7 * DAY
  if (!movingTowards) return { etaDate: null, weeklyChange }
  const etaX = (targetWeight - t.intercept) / t.slope
  if (!isFinite(etaX) || etaX <= last.date) return { etaDate: null, weeklyChange }
  return { etaDate: Math.round(etaX), weeklyChange }
}

export function computeProgress(start: number, current: number, target: number): number {
  if (start === target) return current === target ? 100 : 0
  const total = start - target
  const done = start - current
  const pct = (done / total) * 100
  return Math.max(0, Math.min(100, pct))
}
