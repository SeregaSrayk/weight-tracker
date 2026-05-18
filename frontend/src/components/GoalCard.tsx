import { Pencil, Target, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Progress } from '@/components/ui/progress'
import { fmtDate, fmtDelta, fmtWeight } from '@/lib/format'
import { computeProgress, projectETA } from '@/lib/stats'
import type { models } from '../../wailsjs/go/models'

type Props = {
  goal: models.Goal | null
  items: models.Measurement[]
  onEdit: () => void
  onClear: () => void
}

export function GoalCard({ goal, items, onEdit, onClear }: Props) {
  if (!goal?.hasGoal) {
    return (
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <Target className="h-5 w-5" /> Цель
          </CardTitle>
          <CardDescription>Поставь цель, чтобы видеть прогресс и прогноз</CardDescription>
        </CardHeader>
        <CardContent>
          <Button onClick={onEdit}>Поставить цель</Button>
        </CardContent>
      </Card>
    )
  }

  const sorted = [...items].sort((a, b) => a.date - b.date)
  const last = sorted[sorted.length - 1]
  const current = last?.weight ?? goal.startWeight
  const pct = computeProgress(goal.startWeight, current, goal.targetWeight)
  const remaining = current - goal.targetWeight
  const { etaDate, weeklyChange } = projectETA(items, goal.targetWeight)

  return (
    <Card>
      <CardHeader className="flex flex-row items-start justify-between">
        <div>
          <CardTitle className="flex items-center gap-2">
            <Target className="h-5 w-5" /> Цель
          </CardTitle>
          <CardDescription>
            {fmtWeight(goal.startWeight)} → {fmtWeight(goal.targetWeight)} · до {fmtDate(goal.targetDate)}
          </CardDescription>
        </div>
        <div className="flex gap-1">
          <Button variant="ghost" size="icon" onClick={onEdit} aria-label="Изменить цель">
            <Pencil className="h-4 w-4" />
          </Button>
          <Button variant="ghost" size="icon" onClick={onClear} aria-label="Удалить цель">
            <Trash2 className="h-4 w-4" />
          </Button>
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="space-y-2">
          <div className="flex justify-between text-sm">
            <span className="text-muted-foreground">Прогресс</span>
            <span className="font-medium">{pct.toFixed(0)}%</span>
          </div>
          <Progress value={pct} />
        </div>

        <div className="grid grid-cols-3 gap-3 text-sm">
          <Stat label="Сейчас" value={fmtWeight(current)} />
          <Stat
            label="Осталось"
            value={remaining > 0 ? fmtWeight(remaining) : 'Цель достигнута 🎉'}
          />
          <Stat
            label="Темп"
            value={weeklyChange != null ? `${fmtDelta(weeklyChange)} / нед` : '—'}
          />
        </div>

        {etaDate ? (
          (() => {
            const diffDays = Math.round((etaDate - goal.targetDate) / 86400)
            const ahead = diffDays < 0
            const behind = diffDays > 0
            return (
              <div className="rounded-md border bg-muted/30 px-3 py-2 text-sm">
                <div className="text-muted-foreground">При текущем темпе достигнешь</div>
                <div className="mt-0.5 flex items-baseline gap-2">
                  <span className="font-semibold">{fmtDate(etaDate)}</span>
                  {ahead && (
                    <span className="text-xs text-emerald-500">с запасом {Math.abs(diffDays)} дн.</span>
                  )}
                  {behind && (
                    <span className="text-xs text-rose-500">опаздываешь на {diffDays} дн.</span>
                  )}
                  {!ahead && !behind && (
                    <span className="text-xs text-muted-foreground">точно к дедлайну</span>
                  )}
                </div>
              </div>
            )
          })()
        ) : weeklyChange != null && weeklyChange > 0 && current > goal.targetWeight ? (
          <div className="rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-muted-foreground">
            Темп идёт не в ту сторону — за неделю +{weeklyChange.toFixed(1)} кг. Цель пока недостижима по тренду.
          </div>
        ) : null}
      </CardContent>
    </Card>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <div className="text-muted-foreground">{label}</div>
      <div className="font-medium text-base">{value}</div>
    </div>
  )
}
