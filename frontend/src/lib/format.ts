import { format } from 'date-fns'
import { ru } from 'date-fns/locale'

export function fmtDate(unixSeconds: number): string {
  return format(new Date(unixSeconds * 1000), 'd MMM yyyy', { locale: ru })
}

export function fmtDateShort(unixSeconds: number): string {
  return format(new Date(unixSeconds * 1000), 'd MMM', { locale: ru })
}

export function fmtDateInput(unixSeconds: number): string {
  return format(new Date(unixSeconds * 1000), 'yyyy-MM-dd')
}

export function parseDateInput(value: string): number {
  const [y, m, d] = value.split('-').map(Number)
  const dt = new Date(y, (m || 1) - 1, d || 1, 12, 0, 0, 0)
  return Math.floor(dt.getTime() / 1000)
}

export function fmtWeight(kg: number): string {
  return kg.toFixed(1) + ' кг'
}

export function fmtDelta(kg: number): string {
  const sign = kg > 0 ? '+' : ''
  return sign + kg.toFixed(1) + ' кг'
}

export function todayUnix(): number {
  const d = new Date()
  d.setHours(12, 0, 0, 0)
  return Math.floor(d.getTime() / 1000)
}

export function dateFromUnix(unix: number): Date {
  return new Date(unix * 1000)
}

export function unixFromDate(d: Date): number {
  const local = new Date(d.getFullYear(), d.getMonth(), d.getDate(), 12, 0, 0, 0)
  return Math.floor(local.getTime() / 1000)
}

export function pluralRu(n: number, forms: [string, string, string]): string {
  const abs = Math.abs(n) % 100
  const n1 = abs % 10
  if (abs > 10 && abs < 20) return forms[2]
  if (n1 > 1 && n1 < 5) return forms[1]
  if (n1 === 1) return forms[0]
  return forms[2]
}
