import { bmrMifflin, caloriesFromTreadmill } from '@/lib/calories'
import { todayUnix } from '@/lib/format'
import type { models } from '../../wailsjs/go/models'

const DAY = 86400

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

// Стрик — сколько дней подряд держится дефицит (баланс < 0).
// Идём от сегодня назад. Сегодня учитывается только если уже есть данные (calories>0 или сессия).
// Дни без записи обнуляют серию.
export function computeDeficitStreak(
  logs: models.DailyLog[],
  sessions: models.TreadmillSession[],
  measurements: models.Measurement[],
  settings: models.Settings,
): number {
  const profileReady = settings.heightCm > 0 && settings.birthYear > 0 && (settings.sex === 'male' || settings.sex === 'female')
  if (!profileReady) return 0

  const logsByDate = new Map<number, models.DailyLog>()
  for (const l of logs) logsByDate.set(l.date, l)
  const burnedByDate = new Map<number, number>()
  for (const s of sessions) {
    if (s.active) continue
    const w = weightAtDate(measurements, s.date)
    burnedByDate.set(s.date, (burnedByDate.get(s.date) ?? 0) + caloriesFromTreadmill(s.speedKmh, s.seconds, w))
  }

  const today = todayUnix()
  let streak = 0

  for (let i = 0; i < 365; i++) {
    const d = today - i * DAY
    const log = logsByDate.get(d)
    const burned = burnedByDate.get(d) ?? 0
    const consumed = log?.calories ?? 0
    const hasData = consumed > 0 || burned > 0

    if (!hasData) {
      // Сегодня без данных — стрик не считаем, но и не обрываем; идём проверять вчера.
      if (i === 0) continue
      // Любой более ранний день без записи — обрыв.
      break
    }

    const w = weightAtDate(measurements, d)
    const ageOnDay = new Date(d * 1000).getFullYear() - settings.birthYear
    const bmr = bmrMifflin(settings.sex, w, settings.heightCm, ageOnDay)
    if (bmr <= 0) break

    const balance = consumed - bmr - burned
    if (balance < 0) {
      streak += 1
    } else {
      break
    }
  }

  return streak
}
