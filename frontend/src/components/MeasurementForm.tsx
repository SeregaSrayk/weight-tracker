import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Camera, Loader2, Plus, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { DatePicker } from '@/components/ui/date-picker'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { dateFromUnix, todayUnix, unixFromDate } from '@/lib/format'
import { PickPhoto, RemovePhoto } from '../../wailsjs/go/main/App'
import type { models } from '../../wailsjs/go/models'

export type MeasurementDraft = {
  id: number | null
  date: number
  weight: number
  note: string
  photoPaths: string[]
}

type Props = {
  initial?: models.Measurement | null
  onSubmit: (draft: MeasurementDraft) => Promise<void> | void
  onCancel: () => void
  submitLabel?: string
}

export function MeasurementForm({ initial, onSubmit, onCancel, submitLabel = 'Сохранить' }: Props) {
  const [date, setDate] = useState(initial ? initial.date : todayUnix())
  const [weight, setWeight] = useState(initial ? String(initial.weight) : '')
  const [note, setNote] = useState(initial?.note ?? '')
  const [photoPaths, setPhotoPaths] = useState<string[]>(initial?.photoPaths ?? [])
  const [picking, setPicking] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const initialPhotosRef = useRef<Set<string>>(new Set(initial?.photoPaths ?? []))
  const photoPathsRef = useRef<string[]>(photoPaths)
  const submittedRef = useRef(false)

  useEffect(() => {
    photoPathsRef.current = photoPaths
  }, [photoPaths])

  useEffect(() => {
    if (initial) {
      setDate(initial.date)
      setWeight(String(initial.weight))
      setNote(initial.note)
      setPhotoPaths(initial.photoPaths)
      initialPhotosRef.current = new Set(initial.photoPaths)
    }
  }, [initial])

  useEffect(() => {
    return () => {
      if (submittedRef.current) return
      const initialSet = initialPhotosRef.current
      const orphans = photoPathsRef.current.filter((p) => !initialSet.has(p))
      orphans.forEach((p) => RemovePhoto(p).catch(() => undefined))
    }
  }, [])

  async function handlePickPhoto() {
    setPicking(true)
    setError(null)
    try {
      const next = await PickPhoto()
      if (!next) return
      setPhotoPaths((prev) => [...prev, next])
    } catch (e: any) {
      setError(e?.message ?? String(e))
    } finally {
      setPicking(false)
    }
  }

  function handleRemovePhoto(rel: string) {
    setPhotoPaths((prev) => prev.filter((p) => p !== rel))
    if (!initialPhotosRef.current.has(rel)) {
      RemovePhoto(rel).catch(() => undefined)
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    const w = parseFloat(weight.replace(',', '.'))
    if (!isFinite(w) || w <= 0 || w > 500) {
      setError('Введите вес от 1 до 500 кг')
      return
    }
    setSubmitting(true)
    try {
      submittedRef.current = true
      await onSubmit({
        id: initial?.id ?? null,
        date,
        weight: w,
        note,
        photoPaths,
      })
    } catch (e: any) {
      submittedRef.current = false
      setError(e?.message ?? String(e))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      <div className="grid grid-cols-2 gap-4">
        <div className="space-y-2">
          <Label>Дата</Label>
          <DatePicker
            value={dateFromUnix(date)}
            onChange={(d) => d && setDate(unixFromDate(d))}
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="weight">Вес, кг</Label>
          <Input
            id="weight"
            type="number"
            step="0.1"
            min="1"
            max="500"
            placeholder="78.4"
            value={weight}
            onChange={(e) => setWeight(e.target.value)}
            required
            autoFocus={!initial}
          />
        </div>
      </div>

      <div className="space-y-2">
        <Label htmlFor="note">Заметка (опционально)</Label>
        <Textarea
          id="note"
          value={note}
          onChange={(e) => setNote(e.target.value)}
          placeholder="Самочувствие, режим, что меняли..."
          rows={3}
        />
      </div>

      <div className="space-y-2">
        <Label>Фото ({photoPaths.length})</Label>
        <div className="flex flex-wrap gap-2">
          {photoPaths.map((p) => (
            <div
              key={p}
              className="relative w-24 h-24 rounded-lg overflow-hidden border border-border bg-muted group"
            >
              <img src={`/photos/${p}`} alt="" className="w-full h-full object-cover" />
              <button
                type="button"
                onClick={() => handleRemovePhoto(p)}
                className="absolute top-1 right-1 bg-black/60 text-white rounded-full p-1 opacity-0 group-hover:opacity-100 transition-opacity"
                aria-label="Удалить фото"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
          ))}
          <button
            type="button"
            onClick={handlePickPhoto}
            disabled={picking}
            className="w-24 h-24 rounded-lg border-2 border-dashed border-border bg-background hover:border-primary hover:text-primary text-muted-foreground flex flex-col items-center justify-center gap-1 text-xs disabled:opacity-50"
          >
            {picking ? (
              <Loader2 className="h-5 w-5 animate-spin" />
            ) : photoPaths.length === 0 ? (
              <>
                <Camera className="h-5 w-5" />
                Добавить
              </>
            ) : (
              <>
                <Plus className="h-5 w-5" />
                Ещё
              </>
            )}
          </button>
        </div>
      </div>

      {error && <div className="text-sm text-destructive">{error}</div>}

      <div className="flex justify-end gap-2 pt-2">
        <Button type="button" variant="ghost" onClick={onCancel} disabled={submitting}>
          Отмена
        </Button>
        <Button type="submit" disabled={submitting}>
          {submitting && <Loader2 className="h-4 w-4 animate-spin" />}
          {submitLabel}
        </Button>
      </div>
    </form>
  )
}
