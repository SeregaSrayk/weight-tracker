// Расчёт калорий, сожжённых на беговой дорожке.
// Формула ACSM для ходьбы (без наклона):
//   VO2 (мл/кг/мин) = 0.1 × скорость(м/мин) + 3.5
// Калории/мин = VO2 × вес × 5 / 1000
// Для бега (скорость > 6.5 км/ч) формула другая:
//   VO2 = 0.2 × скорость(м/мин) + 3.5
// Возвращает 0, если данных недостаточно.

const RUN_THRESHOLD_KMH = 6.5

export function caloriesFromTreadmill(speedKmh: number, seconds: number, weightKg: number | null): number {
  if (!weightKg || weightKg <= 0) return 0
  if (speedKmh <= 0 || seconds <= 0) return 0
  const metersPerMin = (speedKmh * 1000) / 60
  const factor = speedKmh >= RUN_THRESHOLD_KMH ? 0.2 : 0.1
  const vo2 = factor * metersPerMin + 3.5
  const kcalPerMin = (vo2 * weightKg * 5) / 1000
  return (kcalPerMin * seconds) / 60
}

export function fmtKcal(value: number): string {
  if (value <= 0) return '0 ккал'
  if (value < 10) return value.toFixed(1) + ' ккал'
  return Math.round(value) + ' ккал'
}

// BMR по Миффлину–Сан Жеору. weightKg/heightCm/age положительные, sex 'male'|'female'.
// Возвращает 0, если данных недостаточно.
export function bmrMifflin(
  sex: string,
  weightKg: number | null,
  heightCm: number,
  age: number,
): number {
  if (!weightKg || weightKg <= 0) return 0
  if (heightCm <= 0 || age <= 0) return 0
  if (sex !== 'male' && sex !== 'female') return 0
  const base = 10 * weightKg + 6.25 * heightCm - 5 * age
  return sex === 'male' ? base + 5 : base - 161
}

// 1 кг жировой ткани ≈ 7700 ккал (включает воду адипоцитов).
// Стандарт спортивной диетологии (Wishnofsky 1958, актуализирован).
export const KCAL_PER_KG_FAT = 7700

// Физический предел отдачи жира организмом: ~31 ккал на кг жировой ткани в сутки.
// Lyle McDonald, на основе исследований метаболизма очень тучных пациентов.
const MAX_KCAL_PER_KG_FAT_PER_DAY = 31

// Грубая оценка % жира по формуле Deurenberg:
// BF% = 1.20·BMI + 0.23·age − 10.8·sex(1=м,0=ж) − 5.4
// Точность ±4%, но для прикидки физпредела достаточно.
export function estimateBodyFatKg(
  sex: string,
  weightKg: number | null,
  heightCm: number,
  age: number,
): number {
  if (!weightKg || weightKg <= 0 || heightCm <= 0 || age <= 0) return 0
  if (sex !== 'male' && sex !== 'female') return 0
  const bmi = weightKg / Math.pow(heightCm / 100, 2)
  const sexFactor = sex === 'male' ? 1 : 0
  const bfPct = 1.2 * bmi + 0.23 * age - 10.8 * sexFactor - 5.4
  const clamped = Math.min(60, Math.max(5, bfPct))
  return weightKg * (clamped / 100)
}

// Максимально возможная потеря жира за сутки в граммах.
export function maxFatLossGramsPerDay(fatKg: number): number {
  if (fatKg <= 0) return 0
  return (fatKg * MAX_KCAL_PER_KG_FAT_PER_DAY / KCAL_PER_KG_FAT) * 1000
}

// Перевод дневного баланса в граммы жира с учётом физпредела.
// fatKg — текущая жировая масса (нужна для оценки максимума отдачи/отложения).
// Возвращаем положительное число при потере, отрицательное при наборе.
// Симметрично капаем оба направления одним и тем же лимитом 31 ккал/кг жира/день.
export function fatDeltaGrams(balanceKcal: number, fatKg = 0): number {
  const naive = (-balanceKcal / KCAL_PER_KG_FAT) * 1000
  if (fatKg <= 0) return naive
  const maxAbs = maxFatLossGramsPerDay(fatKg)
  if (naive > maxAbs) return maxAbs
  if (naive < -maxAbs) return -maxAbs
  return naive
}

// Сколько ккал баланса не уйдёт в жир (вода, гликоген, мышцы при дефиците;
// тепло/DIT/гликоген/мышцы при профиците). Возвращает положительную величину
// «лишних» ккал, которые жир не сможет принять/отдать за сутки.
export function nonFatKcal(balanceKcal: number, fatKg: number): number {
  if (fatKg <= 0) return 0
  const maxFatKcal = fatKg * MAX_KCAL_PER_KG_FAT_PER_DAY
  const abs = Math.abs(balanceKcal)
  return Math.max(0, abs - maxFatKcal)
}

// Совместимость со старым именем
export const nonFatLossKcal = nonFatKcal

export function fmtFatGrams(grams: number): string {
  const sign = grams > 0 ? '−' : grams < 0 ? '+' : ''
  const abs = Math.abs(Math.round(grams))
  return `${sign}${abs} г`
}
