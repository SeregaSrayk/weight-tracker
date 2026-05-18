import { useCallback, useEffect, useMemo, useState } from 'react'
import { LineChart as LineIcon, ListChecks, Images, Settings as SettingsIcon, Plus, Loader2, Activity, CalendarDays, Flame, Footprints } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Toaster } from '@/components/ui/toaster'
import { useConfirm } from '@/hooks/use-confirm'
import { useToast } from '@/hooks/use-toast'
import { DailyCharts } from '@/components/DailyCharts'
import { DailyPanel } from '@/components/DailyPanel'
import { GoalCard } from '@/components/GoalCard'
import { GoalDialog } from '@/components/GoalDialog'
import { MeasurementForm, type MeasurementDraft } from '@/components/MeasurementForm'
import { MeasurementsTable } from '@/components/MeasurementsTable'
import { PhotosGallery } from '@/components/PhotosGallery'
import { SettingsPanel } from '@/components/SettingsPanel'
import { TreadmillBLEPanel } from '@/components/TreadmillBLEPanel'
import { WeightChart } from '@/components/WeightChart'
import { applyTheme, watchSystemTheme, type Theme } from '@/lib/theme'
import { fmtDate, fmtDelta, fmtWeight, pluralRu, todayUnix } from '@/lib/format'
import {
  AddMeasurement,
  ClearGoal,
  DeleteMeasurement,
  GetGoal,
  GetSettings,
  ListDailyLogs,
  ListMeasurements,
  ListTreadmillSessionsRange,
  SetGoal,
  UpdateMeasurement,
} from '../wailsjs/go/main/App'
import { EventsOn } from '../wailsjs/runtime/runtime'
import { computeDeficitStreak } from '@/lib/streak'
import type { models } from '../wailsjs/go/models'

type ModalState =
  | { kind: 'closed' }
  | { kind: 'add' }
  | { kind: 'edit'; measurement: models.Measurement }

export default function App() {
  const { toast } = useToast()
  const confirm = useConfirm()
  const [items, setItems] = useState<models.Measurement[]>([])
  const [goal, setGoal] = useState<models.Goal | null>(null)
  const [settings, setSettings] = useState<models.Settings | null>(null)
  const [streak, setStreak] = useState(0)
  const [loading, setLoading] = useState(true)
  const [tab, setTab] = useState('dashboard')
  const [modal, setModal] = useState<ModalState>({ kind: 'closed' })
  const [goalOpen, setGoalOpen] = useState(false)
  const [photoOpenId, setPhotoOpenId] = useState<number | null>(null)

  const reload = useCallback(async () => {
    const today = todayUnix()
    const from = today - 89 * 86400
    const [ms, g, s, logs, sessions] = await Promise.all([
      ListMeasurements(),
      GetGoal(),
      GetSettings(),
      ListDailyLogs(from, today),
      ListTreadmillSessionsRange(from, today),
    ])
    setItems(ms)
    setGoal(g)
    setSettings(s)
    setStreak(computeDeficitStreak(logs, sessions, ms, s))
  }, [])

  useEffect(() => {
    ;(async () => {
      try {
        await reload()
      } catch (e: any) {
        toast({ title: 'Не удалось загрузить данные', description: e?.message ?? String(e), variant: 'destructive' })
      } finally {
        setLoading(false)
      }
    })()
  }, [reload, toast])

  useEffect(() => {
    if (!settings) return
    applyTheme(settings.theme as Theme)
    return watchSystemTheme(() => settings.theme as Theme)
  }, [settings])

  useEffect(() => {
    return EventsOn('measurements:changed', () => {
      reload().catch(() => undefined)
    })
  }, [reload])

  const lastWeight = useMemo(() => {
    if (items.length === 0) return null
    const sorted = [...items].sort((a, b) => a.date - b.date)
    return sorted[sorted.length - 1]
  }, [items])

  const previousWeight = useMemo(() => {
    if (items.length < 2) return null
    const sorted = [...items].sort((a, b) => a.date - b.date)
    return sorted[sorted.length - 2]
  }, [items])

  async function handleSubmitMeasurement(draft: MeasurementDraft) {
    try {
      const input = {
        date: draft.date,
        weight: draft.weight,
        note: draft.note,
        photoPaths: draft.photoPaths,
      } as models.MeasurementInput
      if (draft.id == null) {
        await AddMeasurement(input)
        toast({ title: 'Замер добавлен' })
      } else {
        await UpdateMeasurement(draft.id, input)
        toast({ title: 'Замер обновлён' })
      }
      setModal({ kind: 'closed' })
      await reload()
    } catch (e: any) {
      toast({ title: 'Ошибка', description: e?.message ?? String(e), variant: 'destructive' })
    }
  }

  async function handleDeleteMeasurement(m: models.Measurement) {
    const ok = await confirm({
      title: 'Удалить замер?',
      description: `${fmtDate(m.date)} · ${fmtWeight(m.weight)}. Фото тоже удалятся.`,
      confirmLabel: 'Удалить',
      destructive: true,
    })
    if (!ok) return
    try {
      await DeleteMeasurement(m.id)
      toast({ title: 'Замер удалён' })
      await reload()
    } catch (e: any) {
      toast({ title: 'Не удалось удалить', description: e?.message ?? String(e), variant: 'destructive' })
    }
  }

  async function handleSaveGoal(input: { startWeight: number; targetWeight: number; startDate: number; targetDate: number }) {
    await SetGoal(input as models.GoalInput)
    toast({ title: 'Цель сохранена' })
    await reload()
  }

  async function handleClearGoal() {
    const ok = await confirm({
      title: 'Удалить цель?',
      description: 'Прогресс и прогноз пропадут. Можно будет поставить новую.',
      confirmLabel: 'Удалить',
      destructive: true,
    })
    if (!ok) return
    await ClearGoal()
    await reload()
  }

  function handleSettingsChange(next: models.Settings) {
    setSettings(next)
    applyTheme(next.theme as Theme)
  }

  if (loading) {
    return (
      <div className="h-full grid place-items-center">
        <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
      </div>
    )
  }

  return (
    <div className="min-h-screen bg-background text-foreground">
      <header className="sticky top-0 z-30 border-b border-border/50 bg-background/70 backdrop-blur-md">
        <div className="mx-auto max-w-6xl px-6 py-3 flex items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <div className="rounded-lg bg-gradient-to-br from-indigo-500 to-violet-600 p-1.5 shadow-md shadow-violet-600/20">
              <Activity className="h-4 w-4 text-white" />
            </div>
            <span className="font-semibold tracking-tight">Weight Tracker</span>

            {lastWeight && (
              <div className="ml-2 hidden sm:flex items-center gap-2 rounded-full border border-border/60 bg-muted/40 px-3 py-1 text-sm">
                <span className="font-semibold tabular-nums">{fmtWeight(lastWeight.weight)}</span>
                {previousWeight && (
                  <span
                    className={`text-xs font-medium tabular-nums ${
                      lastWeight.weight - previousWeight.weight < 0
                        ? 'text-emerald-500'
                        : lastWeight.weight - previousWeight.weight > 0
                        ? 'text-rose-500'
                        : 'text-muted-foreground'
                    }`}
                  >
                    {fmtDelta(lastWeight.weight - previousWeight.weight)}
                  </span>
                )}
              </div>
            )}

            {streak > 0 && (
              <span
                className="hidden sm:inline-flex items-center gap-1 rounded-full border border-orange-500/40 bg-orange-500/10 px-2.5 py-1 text-xs font-medium text-orange-500"
                title={`${streak} ${pluralRu(streak, ['день', 'дня', 'дней'])} подряд в дефиците калорий`}
              >
                <Flame className="h-3.5 w-3.5" />
                {streak} {pluralRu(streak, ['день', 'дня', 'дней'])}
              </span>
            )}
          </div>
          <Button onClick={() => setModal({ kind: 'add' })} className="shadow-md shadow-primary/20">
            <Plus className="h-4 w-4" /> Новый замер
          </Button>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-6 py-6">
        <Tabs value={tab} onValueChange={setTab}>
          <TabsList>
            <TabsTrigger value="dashboard"><LineIcon className="h-4 w-4 mr-1.5" />Дашборд</TabsTrigger>
            <TabsTrigger value="day"><CalendarDays className="h-4 w-4 mr-1.5" />День</TabsTrigger>
            <TabsTrigger value="treadmill"><Footprints className="h-4 w-4 mr-1.5" />Дорожка</TabsTrigger>
            <TabsTrigger value="measurements"><ListChecks className="h-4 w-4 mr-1.5" />Замеры</TabsTrigger>
            <TabsTrigger value="photos"><Images className="h-4 w-4 mr-1.5" />Фото</TabsTrigger>
            <TabsTrigger value="settings"><SettingsIcon className="h-4 w-4 mr-1.5" />Настройки</TabsTrigger>
          </TabsList>

          <TabsContent value="dashboard" className="space-y-6">
            <div className="grid gap-6 lg:grid-cols-3">
              <div className="lg:col-span-2">
                <WeightChart items={items} goal={goal} />
              </div>
              <div>
                <GoalCard
                  goal={goal}
                  items={items}
                  onEdit={() => setGoalOpen(true)}
                  onClear={handleClearGoal}
                />
              </div>
            </div>
            {settings && <DailyCharts settings={settings} />}
          </TabsContent>

          <TabsContent value="day" forceMount className="data-[state=inactive]:hidden">
            {settings && <DailyPanel settings={settings} />}
          </TabsContent>

          <TabsContent value="treadmill">
            <TreadmillBLEPanel />
          </TabsContent>

          <TabsContent value="measurements">
            <div className="rounded-xl border bg-card">
              <MeasurementsTable
                items={items}
                onEdit={(m) => setModal({ kind: 'edit', measurement: m })}
                onDelete={handleDeleteMeasurement}
                onOpenPhoto={(m) => {
                  setPhotoOpenId(m.id)
                  setTab('photos')
                }}
              />
            </div>
          </TabsContent>

          <TabsContent value="photos">
            <PhotosGallery items={items} initialId={photoOpenId} onClearInitial={() => setPhotoOpenId(null)} />
          </TabsContent>

          <TabsContent value="settings">
            {settings && (
              <SettingsPanel settings={settings} onSettingsChange={handleSettingsChange} />
            )}
          </TabsContent>
        </Tabs>
      </main>

      <Dialog
        open={modal.kind !== 'closed'}
        onOpenChange={(o) => {
          if (!o) setModal({ kind: 'closed' })
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{modal.kind === 'edit' ? 'Изменить замер' : 'Новый замер'}</DialogTitle>
            <DialogDescription>
              Дата, вес и опционально — заметка и фото
            </DialogDescription>
          </DialogHeader>
          <MeasurementForm
            initial={modal.kind === 'edit' ? modal.measurement : null}
            onSubmit={handleSubmitMeasurement}
            onCancel={() => setModal({ kind: 'closed' })}
            submitLabel={modal.kind === 'edit' ? 'Сохранить' : 'Добавить'}
          />
        </DialogContent>
      </Dialog>

      <GoalDialog
        open={goalOpen}
        onOpenChange={setGoalOpen}
        goal={goal}
        currentWeight={lastWeight?.weight ?? null}
        onSubmit={handleSaveGoal}
      />

      <Toaster />
    </div>
  )
}
