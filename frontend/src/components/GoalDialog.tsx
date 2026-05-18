import { useEffect, useState, type FormEvent } from 'react'
import { Loader2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { DatePicker } from '@/components/ui/date-picker'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { dateFromUnix, todayUnix, unixFromDate } from '@/lib/format'
import type { models } from '../../wailsjs/go/models'

type Props = {
  open: boolean
  onOpenChange: (open: boolean) => void
  goal: models.Goal | null
  currentWeight: number | null
  onSubmit: (input: { startWeight: number; targetWeight: number; startDate: number; targetDate: number }) => Promise<void>
}

export function GoalDialog({ open, onOpenChange, goal, currentWeight, onSubmit }: Props) {
  const [startWeight, setStartWeight] = useState('')
  const [targetWeight, setTargetWeight] = useState('')
  const [startDate, setStartDate] = useState(todayUnix())
  const [targetDate, setTargetDate] = useState(todayUnix() + 90 * 86400)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!open) return
    if (goal?.hasGoal) {
      setStartWeight(String(goal.startWeight))
      setTargetWeight(String(goal.targetWeight))
      setStartDate(goal.startDate)
      setTargetDate(goal.targetDate)
    } else {
      setStartWeight(currentWeight ? String(currentWeight) : '')
      setTargetWeight('')
      setStartDate(todayUnix())
      setTargetDate(todayUnix() + 90 * 86400)
    }
    setError(null)
  }, [open, goal, currentWeight])

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    const sw = parseFloat(startWeight.replace(',', '.'))
    const tw = parseFloat(targetWeight.replace(',', '.'))
    if (!isFinite(sw) || sw <= 0 || !isFinite(tw) || tw <= 0) {
      setError('Введите корректные значения веса')
      return
    }
    if (targetDate <= startDate) {
      setError('Дата цели должна быть позже стартовой')
      return
    }
    setSubmitting(true)
    setError(null)
    try {
      await onSubmit({ startWeight: sw, targetWeight: tw, startDate, targetDate })
      onOpenChange(false)
    } catch (e: any) {
      setError(e?.message ?? String(e))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{goal?.hasGoal ? 'Изменить цель' : 'Поставить цель'}</DialogTitle>
          <DialogDescription>
            Цель — это вес, к которому ты идёшь, и срок. Прогноз пересчитывается автоматически по тренду.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="grid grid-cols-2 gap-4">
            <div className="space-y-2">
              <Label htmlFor="sw">Стартовый вес, кг</Label>
              <Input id="sw" type="number" step="0.1" value={startWeight} onChange={(e) => setStartWeight(e.target.value)} required />
            </div>
            <div className="space-y-2">
              <Label htmlFor="tw">Целевой вес, кг</Label>
              <Input id="tw" type="number" step="0.1" value={targetWeight} onChange={(e) => setTargetWeight(e.target.value)} required />
            </div>
            <div className="space-y-2">
              <Label>Дата старта</Label>
              <DatePicker value={dateFromUnix(startDate)} onChange={(d) => d && setStartDate(unixFromDate(d))} />
            </div>
            <div className="space-y-2">
              <Label>Дата цели</Label>
              <DatePicker value={dateFromUnix(targetDate)} onChange={(d) => d && setTargetDate(unixFromDate(d))} />
            </div>
          </div>
          {error && <div className="text-sm text-destructive">{error}</div>}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)} disabled={submitting}>
              Отмена
            </Button>
            <Button type="submit" disabled={submitting}>
              {submitting && <Loader2 className="h-4 w-4 animate-spin" />}
              Сохранить
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
