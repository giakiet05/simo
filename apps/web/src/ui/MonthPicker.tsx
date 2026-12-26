import { ChevronDown, ChevronLeft, ChevronRight } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { monthOf, type Month } from '../lib/dates.ts'
import { useLocale } from '../lib/locale.ts'
import { IconButton } from './controls.tsx'

/** A button that opens a calendar of months. */
export function MonthPicker({ value, onChange, className = 'bg-card hover:bg-soft' }: { value: Month; onChange: (month: Month) => void; className?: string }) {
  const { t, month, monthTick, today } = useLocale()
  const [open, setOpen] = useState(false)
  const [year, setYear] = useState(Number(value.slice(0, 4)))
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const dismiss = (event: Event) => {
      const outside = event instanceof KeyboardEvent ? event.key === 'Escape' : !ref.current?.contains(event.target as Node)
      if (outside) setOpen(false)
    }
    document.addEventListener('pointerdown', dismiss)
    document.addEventListener('keydown', dismiss)
    return () => {
      document.removeEventListener('pointerdown', dismiss)
      document.removeEventListener('keydown', dismiss)
    }
  }, [open])
  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => {
          setYear(Number(value.slice(0, 4)))
          setOpen(!open)
        }}
        className={`flex min-h-11 items-center gap-1.5 rounded-[18px] px-4 text-sm font-semibold transition-colors ${className}`}
      >
        {month(value)}
        <ChevronDown aria-hidden="true" size={16} strokeWidth={2.4} />
      </button>
      {open && (
        <div className="absolute z-30 mt-2 w-70 rounded-3xl bg-white p-3 text-ink shadow-[0_12px_40px_rgba(22,33,31,.22)]">
          <div className="flex items-center justify-between">
            <IconButton icon={ChevronLeft} label={String(year - 1)} onClick={() => setYear(year - 1)} />
            <span className="font-semibold">{year}</span>
            <IconButton icon={ChevronRight} label={String(year + 1)} disabled={year >= Number(today.slice(0, 4))} onClick={() => setYear(year + 1)} />
          </div>
          <div className="mt-1 grid grid-cols-4 gap-1">
            {Array.from({ length: 12 }, (_, index) => `${year}-${String(index + 1).padStart(2, '0')}`).map((item) => (
              <button
                key={item}
                type="button"
                aria-label={month(item)}
                aria-pressed={item === value}
                disabled={item > monthOf(today)}
                onClick={() => {
                  onChange(item)
                  setOpen(false)
                }}
                className={`min-h-11 rounded-2xl text-sm disabled:text-[#a9b5b3] ${item === value ? 'bg-brand font-semibold text-white' : 'font-medium enabled:hover:bg-soft'}`}
              >
                {monthTick(item)}
              </button>
            ))}
          </div>
          <button type="button" className="mt-1 min-h-11 w-full rounded-2xl text-sm font-semibold text-brand hover:bg-soft" onClick={() => {
            onChange(monthOf(today))
            setOpen(false)
          }}>
            {t('tx.thisMonth')}
          </button>
        </div>
      )}
    </div>
  )
}
