import { ImageIcon, Pencil, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { fmtDate, fmtDelta, fmtWeight } from '@/lib/format'
import type { models } from '../../wailsjs/go/models'

type Props = {
  items: models.Measurement[]
  onEdit: (m: models.Measurement) => void
  onDelete: (m: models.Measurement) => void
  onOpenPhoto: (m: models.Measurement) => void
}

export function MeasurementsTable({ items, onEdit, onDelete, onOpenPhoto }: Props) {
  if (items.length === 0) {
    return (
      <div className="text-center py-12 text-muted-foreground">
        Замеров пока нет. Добавь первый — с этого начинается прогресс.
      </div>
    )
  }
  const sorted = [...items].sort((a, b) => b.date - a.date)
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Дата</TableHead>
          <TableHead>Вес</TableHead>
          <TableHead>Δ</TableHead>
          <TableHead>Фото</TableHead>
          <TableHead>Заметка</TableHead>
          <TableHead className="text-right">Действия</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {sorted.map((m, idx) => {
          const prev = sorted[idx + 1]
          const delta = prev ? m.weight - prev.weight : null
          const photoCount = m.photoPaths?.length ?? 0
          const firstPhoto = m.photoPaths?.[0]
          return (
            <TableRow key={m.id}>
              <TableCell className="font-medium">{fmtDate(m.date)}</TableCell>
              <TableCell>{fmtWeight(m.weight)}</TableCell>
              <TableCell className={delta == null ? 'text-muted-foreground' : delta < 0 ? 'text-emerald-500' : delta > 0 ? 'text-rose-500' : ''}>
                {delta == null ? '—' : fmtDelta(delta)}
              </TableCell>
              <TableCell>
                {firstPhoto ? (
                  <button
                    onClick={() => onOpenPhoto(m)}
                    className="relative block w-12 h-12 rounded-md overflow-hidden border border-border hover:ring-2 hover:ring-primary transition-shadow"
                  >
                    <img src={`/photos/${firstPhoto}`} alt="" className="w-full h-full object-cover" />
                    {photoCount > 1 && (
                      <span className="absolute -top-1 -right-1 bg-primary text-primary-foreground text-[10px] font-bold rounded-full min-w-[18px] h-[18px] inline-flex items-center justify-center px-1">
                        {photoCount}
                      </span>
                    )}
                  </button>
                ) : (
                  <span className="text-muted-foreground inline-flex items-center"><ImageIcon className="h-4 w-4" /></span>
                )}
              </TableCell>
              <TableCell className="max-w-[280px] truncate text-muted-foreground">{m.note || '—'}</TableCell>
              <TableCell className="text-right">
                <Button variant="ghost" size="icon" onClick={() => onEdit(m)} aria-label="Редактировать">
                  <Pencil className="h-4 w-4" />
                </Button>
                <Button variant="ghost" size="icon" onClick={() => onDelete(m)} aria-label="Удалить">
                  <Trash2 className="h-4 w-4" />
                </Button>
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}
