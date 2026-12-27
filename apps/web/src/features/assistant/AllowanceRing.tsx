import { CircleAlert } from 'lucide-react'
import { useCallback, useRef, useState } from 'react'
import { useLocale } from '../../lib/locale.ts'
import { useDismiss } from '../../ui/dismiss.ts'
import { timeLeft, type Allowance } from './allowance.ts'

// From this share on it turns yellow, like a monthly limit that is 75% used.
const low = 25

/** The ring in the header. It empties during the day and opens the details. */
export function AllowanceRing({ allowance: { left, resetsAt } }: { allowance: Allowance }) {
  const { t, time } = useLocale()
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  useDismiss(ref, open, useCallback(() => setOpen(false), []))
  const label = t('ai.allowanceLeft', { percent: left })
  const [ring, bar, ink] = left <= 0 ? ['text-error', 'bg-expense', 'text-loss-ink'] : left <= low ? ['text-near', 'bg-near', 'text-near-ink'] : ['text-brand', 'bg-brand', 'text-brand']
  const { hours, minutes } = timeLeft(resetsAt)
  const wait = [hours > 0 && t('ai.allowanceHours', { count: hours }), (minutes > 0 || hours === 0) && t('ai.allowanceMinutes', { count: minutes })].filter(Boolean).join(' ')
  return (
    // On a phone the bubble hangs from the page header, which is as wide as the screen.
    <div ref={ref} className="sm:relative">
      <button type="button" aria-expanded={open} aria-label={`${t('ai.allowance')}, ${label}`} title={t('ai.allowance')} onClick={() => setOpen(!open)} className={`flex size-11 items-center justify-center rounded-2xl transition-colors hover:bg-soft ${ring}`}>
        {left <= 0 ? (
          <CircleAlert aria-hidden="true" size={22} strokeWidth={2.4} />
        ) : (
          <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" className="-rotate-90">
            <circle cx="12" cy="12" r="9" className="stroke-track" />
            <circle cx="12" cy="12" r="9" pathLength="100" strokeDasharray={`${left} 100`} />
          </svg>
        )}
      </button>
      {open && (
        <div className="absolute top-full right-0 z-30 mt-2 w-75 max-w-[calc(100vw-2rem)] rounded-3xl bg-white p-4.5 text-ink shadow-[0_12px_40px_rgba(22,33,31,.22)]">
          <div className="flex items-baseline justify-between gap-3">
            <span className="text-sm font-medium">{t('ai.allowance')}</span>
            <span className={`text-lg font-semibold ${ink}`}>{label}</span>
          </div>
          <span className="mt-2.5 block h-2.5 overflow-hidden rounded-full bg-rail"><span className={`block h-full rounded-full ${bar}`} style={{ width: `${left}%` }} /></span>
          <div className="mt-2.5 flex flex-wrap justify-between gap-x-3 text-sm text-muted">
            <span>{t('ai.allowanceResets', { time: time(resetsAt.getTime()) })}</span>
            <span>{t('ai.allowanceIn', { time: wait })}</span>
          </div>
        </div>
      )}
    </div>
  )
}
