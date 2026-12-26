import { Equal } from 'lucide-react'
import { useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { moved } from '../lib/order.ts'
import { useLocale } from '../lib/locale.ts'

interface SortableProps<T> {
  items: T[]
  /** Stores the new order. False puts the items back. */
  onSort: (ids: string[]) => Promise<boolean>
  children: (item: T) => ReactNode
}

/** A list whose rows are dragged by a handle, or moved with the arrow keys while the handle is focused. */
export function Sortable<T extends { id: string; name: string }>({ items, onSort, children }: SortableProps<T>) {
  const { t } = useLocale()
  const rows = useRef(new Map<string, HTMLElement>())
  const [held, setHeld] = useState<string | null>(null)
  const saved = items.map((item) => item.id)
  // The new order only stands in for the items it was made from, so fresh data always wins.
  const [draft, setDraft] = useState<{ from: string; ids: string[] } | null>(null)
  const ids = draft && draft.from === saved.join() ? draft.ids : saved
  const sorted = ids.flatMap((id) => items.find((item) => item.id === id) ?? [])

  const place = (id: string, index: number): string[] => {
    const next = moved(ids, id, index)
    setDraft({ from: saved.join(), ids: next })
    return next
  }
  const store = async (next: string[]) => {
    if (next.join() !== saved.join() && !(await onSort(next))) setDraft(null)
  }
  // Changing places moves the held row in the page, which would end a pointer capture on its
  // handle. The window hears the pointer until it is released, wherever the row is by then.
  const grab = (id: string) => {
    const listening = new AbortController()
    const listen = { signal: listening.signal }
    let next = ids
    const finish = () => {
      listening.abort()
      setHeld(null)
    }
    setHeld(id)
    window.addEventListener('pointermove', (event) => {
      // A row changes place once the pointer passes the middle of the next one.
      const index = ids.filter((other) => {
        const box = rows.current.get(other)?.getBoundingClientRect()
        return other !== id && box && box.top + box.height / 2 < event.clientY
      }).length
      next = place(id, index)
    }, listen)
    window.addEventListener('pointerup', () => {
      finish()
      void store(next)
    }, listen)
    window.addEventListener('pointercancel', () => {
      finish()
      setDraft(null)
    }, listen)
  }
  const press = (event: KeyboardEvent, id: string) => {
    const step = event.key === 'ArrowUp' ? -1 : event.key === 'ArrowDown' ? 1 : 0
    if (step === 0) return
    event.preventDefault()
    void store(place(id, ids.indexOf(id) + step))
  }
  return (
    <ul>
      {sorted.map((item) => (
        <li
          key={item.id}
          ref={(element) => {
            if (element) rows.current.set(item.id, element)
            else rows.current.delete(item.id)
          }}
          className={`relative ${held === item.id ? 'z-10 rounded-[20px] bg-white shadow-[0_6px_20px_rgba(22,33,31,.16)]' : ''}`}
        >
          {children(item)}
          <button
            type="button"
            aria-label={t('common.moveItem', { name: item.name })}
            title={t('common.sort')}
            onKeyDown={(event) => press(event, item.id)}
            onPointerDown={(event) => {
              if (!event.isPrimary || event.button !== 0) return
              // Without this a mouse drag would select text on its way.
              event.preventDefault()
              event.currentTarget.focus()
              grab(item.id)
            }}
            className="absolute inset-y-0 right-1 flex w-11 cursor-grab touch-none items-center justify-center rounded-2xl text-muted active:cursor-grabbing"
          >
            <Equal aria-hidden="true" size={18} />
          </button>
        </li>
      ))}
    </ul>
  )
}
