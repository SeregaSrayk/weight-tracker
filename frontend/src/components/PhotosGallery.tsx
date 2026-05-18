import { useEffect, useMemo, useState } from 'react'
import { ChevronLeft, ChevronRight, GitCompare } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { fmtDate, fmtDelta, fmtWeight } from '@/lib/format'
import type { models } from '../../wailsjs/go/models'

type FlatPhoto = {
  key: string
  measurement: models.Measurement
  path: string
}

type Props = {
  items: models.Measurement[]
  initialId?: number | null
  onClearInitial?: () => void
}

export function PhotosGallery({ items, initialId, onClearInitial }: Props) {
  const photos = useMemo<FlatPhoto[]>(() => {
    const sorted = [...items].sort((a, b) => b.date - a.date)
    const out: FlatPhoto[] = []
    for (const m of sorted) {
      for (const p of m.photoPaths ?? []) {
        out.push({ key: `${m.id}-${p}`, measurement: m, path: p })
      }
    }
    return out
  }, [items])

  const [openIndex, setOpenIndex] = useState<number | null>(null)
  const [compareOpen, setCompareOpen] = useState(false)
  const itemsWithPhoto = useMemo(
    () => [...items].filter((m) => (m.photoPaths ?? []).length > 0).sort((a, b) => a.date - b.date),
    [items],
  )
  const [beforeId, setBeforeId] = useState<number | null>(null)
  const [afterId, setAfterId] = useState<number | null>(null)
  useEffect(() => {
    if (itemsWithPhoto.length >= 2) {
      setBeforeId(itemsWithPhoto[0].id)
      setAfterId(itemsWithPhoto[itemsWithPhoto.length - 1].id)
    } else if (itemsWithPhoto.length === 1) {
      setBeforeId(itemsWithPhoto[0].id)
      setAfterId(itemsWithPhoto[0].id)
    }
  }, [itemsWithPhoto])
  const beforeM = itemsWithPhoto.find((m) => m.id === beforeId) ?? null
  const afterM = itemsWithPhoto.find((m) => m.id === afterId) ?? null

  useEffect(() => {
    if (initialId == null) return
    const idx = photos.findIndex((p) => p.measurement.id === initialId)
    if (idx >= 0) setOpenIndex(idx)
  }, [initialId, photos])

  useEffect(() => {
    if (openIndex == null) return
    function onKey(e: KeyboardEvent) {
      if (e.key === 'ArrowLeft') setOpenIndex((i) => (i == null ? i : Math.max(0, i - 1)))
      if (e.key === 'ArrowRight') setOpenIndex((i) => (i == null ? i : Math.min(photos.length - 1, i + 1)))
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [openIndex, photos.length])

  if (photos.length === 0) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>Галерея</CardTitle>
          <CardDescription>Привяжи фото к замерам, чтобы видеть как меняешься</CardDescription>
        </CardHeader>
      </Card>
    )
  }

  const opened = openIndex == null ? null : photos[openIndex]
  const canPrev = openIndex != null && openIndex > 0
  const canNext = openIndex != null && openIndex < photos.length - 1

  return (
    <Card>
      <CardHeader className="flex flex-row items-start justify-between">
        <div>
          <CardTitle>Галерея</CardTitle>
          <CardDescription>{photos.length} фото · нажми, чтобы увеличить</CardDescription>
        </div>
        {itemsWithPhoto.length >= 2 && (
          <Button variant="outline" size="sm" onClick={() => setCompareOpen(true)}>
            <GitCompare className="h-4 w-4" />
            Сравнить
          </Button>
        )}
      </CardHeader>
      <CardContent>
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-3">
          {photos.map((p, i) => (
            <button
              key={p.key}
              onClick={() => setOpenIndex(i)}
              className="group relative aspect-[3/4] rounded-lg overflow-hidden border border-border bg-muted hover:ring-2 hover:ring-primary transition-shadow"
            >
              <img src={`/photos/${p.path}`} alt="" className="w-full h-full object-cover" />
              <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/80 to-transparent p-2 text-left">
                <div className="text-xs font-medium text-white">{fmtDate(p.measurement.date)}</div>
                <div className="text-[11px] text-white/80">{fmtWeight(p.measurement.weight)}</div>
              </div>
            </button>
          ))}
        </div>
      </CardContent>

      <Dialog
        open={openIndex != null}
        onOpenChange={(o) => {
          if (!o) {
            setOpenIndex(null)
            onClearInitial?.()
          }
        }}
      >
        <DialogContent className="max-w-4xl">
          {opened && (
            <div className="space-y-3">
              <div className="flex items-baseline justify-between text-sm">
                <div className="text-muted-foreground">
                  {fmtDate(opened.measurement.date)} ·{' '}
                  <span className="text-foreground font-medium">{fmtWeight(opened.measurement.weight)}</span>
                  {opened.measurement.note && <> · {opened.measurement.note}</>}
                </div>
                <div className="text-muted-foreground">
                  {(openIndex ?? 0) + 1} / {photos.length}
                </div>
              </div>
              <div className="relative rounded-lg overflow-hidden bg-muted max-h-[70vh] flex items-center justify-center">
                <img src={`/photos/${opened.path}`} alt="" className="max-w-full max-h-[70vh] object-contain" />
                {canPrev && (
                  <button
                    onClick={() => setOpenIndex((i) => (i == null ? i : i - 1))}
                    className="absolute left-2 top-1/2 -translate-y-1/2 bg-black/60 hover:bg-black/80 text-white rounded-full p-2"
                    aria-label="Предыдущее"
                  >
                    <ChevronLeft className="h-5 w-5" />
                  </button>
                )}
                {canNext && (
                  <button
                    onClick={() => setOpenIndex((i) => (i == null ? i : i + 1))}
                    className="absolute right-2 top-1/2 -translate-y-1/2 bg-black/60 hover:bg-black/80 text-white rounded-full p-2"
                    aria-label="Следующее"
                  >
                    <ChevronRight className="h-5 w-5" />
                  </button>
                )}
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>

      <Dialog open={compareOpen} onOpenChange={setCompareOpen}>
        <DialogContent className="max-w-5xl">
          <div className="space-y-4">
            <div className="grid grid-cols-2 gap-4">
              {(['before', 'after'] as const).map((side) => {
                const value = side === 'before' ? beforeId : afterId
                const setter = side === 'before' ? setBeforeId : setAfterId
                return (
                  <div key={side} className="space-y-1">
                    <div className="text-xs uppercase tracking-wide text-muted-foreground">
                      {side === 'before' ? 'До' : 'После'}
                    </div>
                    <select
                      value={value ?? ''}
                      onChange={(e) => setter(Number(e.target.value))}
                      className="w-full h-9 rounded-md border border-input bg-background px-2 text-sm"
                    >
                      {itemsWithPhoto.map((m) => (
                        <option key={m.id} value={m.id}>
                          {fmtDate(m.date)} — {fmtWeight(m.weight)}
                        </option>
                      ))}
                    </select>
                  </div>
                )
              })}
            </div>

            <div className="grid grid-cols-2 gap-4">
              {[beforeM, afterM].map((m, i) => (
                <div
                  key={i}
                  className="aspect-[3/4] rounded-lg overflow-hidden bg-muted flex items-center justify-center"
                >
                  {m && m.photoPaths.length > 0 ? (
                    <img
                      src={`/photos/${m.photoPaths[0]}`}
                      alt=""
                      className="w-full h-full object-cover"
                    />
                  ) : (
                    <span className="text-muted-foreground text-sm">нет фото</span>
                  )}
                </div>
              ))}
            </div>

            {beforeM && afterM && (
              <div className="rounded-md border bg-muted/30 p-3 text-center">
                {(() => {
                  const dw = afterM.weight - beforeM.weight
                  const days = Math.round((afterM.date - beforeM.date) / 86400)
                  const sign = dw < 0 ? 'text-emerald-500' : dw > 0 ? 'text-rose-500' : ''
                  return (
                    <>
                      <span className={`text-xl font-semibold tabular-nums ${sign}`}>
                        {fmtDelta(dw)}
                      </span>
                      <span className="text-muted-foreground text-sm ml-2">
                        за {Math.abs(days)} {days === 1 || days === -1 ? 'день' : 'дн.'}
                      </span>
                    </>
                  )
                })()}
              </div>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </Card>
  )
}
