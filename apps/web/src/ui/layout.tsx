import { ChevronRight } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { amountSize } from '../lib/color.ts'
import { useLocale } from '../lib/locale.ts'
import { Button } from './controls.tsx'

/** The title row of a page. */
export function PageHeader({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <header className="relative flex min-h-13 flex-wrap items-center justify-between gap-3">
      <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
      <div className="flex flex-wrap items-center gap-3">{children}</div>
    </header>
  )
}

/** A titled part of a page; to adds a link to the full screen. */
export function Section({ title, to, action, children, className = '' }: { title: string; to?: string; action?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={`min-w-0 ${className}`}>
      <div className="flex min-h-11 items-center justify-between">
        <h2 className="text-base font-semibold">{title}</h2>
        {to && (
          <Link to={to} aria-label={title} className="flex size-11 items-center justify-end rounded-2xl text-muted hover:text-brand">
            <ChevronRight aria-hidden="true" size={20} />
          </Link>
        )}
        {action}
      </div>
      {children}
    </section>
  )
}

/** A pale rounded box. */
export function Card({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <div className={`rounded-3xl bg-card ${className}`}>{children}</div>
}

/** A white box with a border, used for the detail next to a list. */
export function Panel({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <section className={`rounded-[28px] border border-line p-5 ${className}`}>{children}</section>
}

/** A label above a value. */
export function Fact({ label, children, className = '' }: { label: string; children: ReactNode; className?: string }) {
  return (
    <div>
      <div className="text-sm text-muted">{label}</div>
      <div className={`text-lg font-semibold ${className}`}>{children}</div>
    </div>
  )
}

/** One line of a list: icon, title, detail and amount. */
export function Row({ icon, title, detail, amount, amountClass = '', long = false, onClick, children }: {
  icon: ReactNode
  title: ReactNode
  detail?: ReactNode
  amount?: ReactNode
  amountClass?: string
  /** Whether a long title may take two lines. */
  long?: boolean
  onClick?: () => void
  children?: ReactNode
}) {
  const content = (
    <>
      {icon}
      <span className="flex min-w-0 flex-1 flex-col leading-snug">
        <span className={`font-medium ${long ? 'line-clamp-2 wrap-anywhere' : 'truncate'}`}>{title}</span>
        {detail && <span className="flex items-center gap-1.5 truncate text-[13px] text-muted">{detail}</span>}
      </span>
      {amount !== undefined && <span className={`font-medium whitespace-nowrap ${typeof amount === 'string' ? amountSize(amount) : ''} ${amountClass}`}>{amount}</span>}
    </>
  )
  const layout = 'flex min-h-14.5 min-w-0 flex-1 items-center gap-3 text-left'
  return (
    <div className="flex items-center gap-1">
      {onClick ? (
        <button type="button" onClick={onClick} className={`${layout} -mx-2 rounded-2xl px-2 hover:bg-soft/60`}>{content}</button>
      ) : (
        <div className={layout}>{content}</div>
      )}
      {children}
    </div>
  )
}

/** A quiet message for a list without items. */
export function Empty({ text, children }: { text: string; children?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-4 px-6 py-10 text-center text-muted">
      <p>{text}</p>
      {children}
    </div>
  )
}

/** Placeholder boxes with the size of the content that is loading. */
export function Skeleton({ heights = [120, 240] }: { heights?: number[] }) {
  const { t } = useLocale()
  return (
    <div role="status" aria-label={t('common.loading')} className="flex flex-col gap-5">
      {heights.map((height, index) => (
        // oxlint-disable-next-line react/no-array-index-key -- the list never changes order
        <div key={index} className="shimmer rounded-3xl bg-line" style={{ height }} />
      ))}
    </div>
  )
}

/** Shows content once data exists, a skeleton before that and a retry when it failed. */
export function Load<T>({ query, heights, children }: {
  query: { data: T | undefined; isError: boolean; refetch: () => unknown }
  heights?: number[]
  children: (data: T) => ReactNode
}) {
  const { t } = useLocale()
  if (query.data !== undefined) return children(query.data)
  if (!query.isError) return <Skeleton heights={heights} />
  return (
    <Empty text={t('net.loadFailed')}>
      <Button kind="soft" onClick={() => query.refetch()}>{t('common.retry')}</Button>
    </Empty>
  )
}
