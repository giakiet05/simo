import { useLayoutEffect, useRef, useState } from 'react'
import type { CategoryTotal, Kind, MonthFlow } from '../api/types.ts'
import { amountSize, kindClass, readable } from '../lib/color.ts'
import type { Month } from '../lib/dates.ts'
import { useLocale } from '../lib/locale.ts'
import { ringParts, type RingPart } from '../lib/ring.ts'
import { useDragScroll, useSwipe } from './drag.ts'
import { Tile } from './Glyph.tsx'
import { LimitUse } from './limit.tsx'

const hiddenAmount = '••••••'

interface MeterProps {
  name: string
  total: string
  limit?: string | null
  /** The amount that fills the whole width. */
  scale: number
  /** Masks money amounts while keeping the bar and limit percentage visible. */
  hidden?: boolean
}

/** Spending of one category: its amount on a shared scale, then how much of its own limit is used. */
export function CategoryMeter({ name, total, limit, scale, hidden = false }: MeterProps) {
  const { money } = useLocale()
  const amountText = hidden ? hiddenAmount : money(total)
  return (
    <span className="flex min-w-0 flex-1 flex-col gap-1.5 text-sm leading-snug">
      <span className="flex justify-between gap-2 font-medium"><span className="truncate">{name}</span><span className={`whitespace-nowrap ${hidden ? '' : amountSize(amountText)}`}>{amountText}</span></span>
      <span className="block h-2.5 rounded-full bg-brand" style={{ width: `${(Number(total) / Math.max(1, scale)) * 100}%`, minWidth: Number(total) > 0 ? 10 : 0 }} />
      {limit && <LimitUse total={total} limit={limit} hidden={hidden} />}
    </span>
  )
}

/** Stands for the hidden category of entries without one, in addresses and API filters. */
export const UNCATEGORIZED = 'none'

/** Categories by spending. The largest one fills the width. */
export function CategoryBars({ items, hidden = false, onPick }: { items: CategoryTotal[]; hidden?: boolean; onPick?: (id: string) => void }) {
  const { t } = useLocale()
  const scale = Math.max(...items.map((item) => Number(item.total)))
  return (
    <div className="flex flex-col">
      {items.map((item) => {
        const id = item.category_id ?? UNCATEGORIZED
        const content = (
          <>
            <Tile icon={item.icon} color={item.color} />
            <CategoryMeter name={item.name ?? t('common.uncategorized')} total={item.total} limit={item.limit} scale={scale} hidden={hidden} />
          </>
        )
        const layout = 'flex items-start gap-3.5 py-2.5 text-left'
        return onPick ? (
          <button key={id} type="button" onClick={() => onPick(id)} className={`${layout} -mx-2 w-[calc(100%+16px)] rounded-2xl px-2 hover:bg-soft/70`}>{content}</button>
        ) : (
          <div key={id} className={layout}>{content}</div>
        )
      })}
    </div>
  )
}

/** Spending of every month; the selected one is dark. It scrolls, by dragging too, and starts at the selected month. */
export function MonthBars({ items, selected, hidden = false }: { items: MonthFlow[]; selected: Month; hidden?: boolean }) {
  const { tick, month, monthTick, money } = useLocale()
  const scroller = useRef<HTMLUListElement>(null)
  const drag = useDragScroll<HTMLUListElement>()
  const largest = Math.max(1, ...items.map((item) => Number(item.expense)))
  useLayoutEffect(() => {
    const list = scroller.current
    const column = list?.querySelector<HTMLElement>('[aria-current]')
    if (list) list.scrollLeft = column ? column.offsetLeft + column.offsetWidth - list.clientWidth : list.scrollWidth
  }, [selected, items.length])
  return (
    <ul
      ref={scroller}
      {...drag}
      className="relative flex cursor-grab touch-pan-x overflow-x-auto pb-1 select-none [scrollbar-width:thin] active:cursor-grabbing"
    >
      {items.map((item, index) => {
        const active = item.month === selected
        const amount = Number(item.expense)
        return (
          <li
            key={item.month}
            aria-current={active || undefined}
            aria-label={hidden ? month(item.month) : `${month(item.month)}: ${money(amount)}`}
            title={hidden ? month(item.month) : `${month(item.month)}: ${money(amount)}`}
            className={`flex min-w-14 flex-1 flex-col items-center text-[13px] leading-tight ${active ? 'font-semibold' : 'text-muted'}`}
          >
            <span className="flex h-36 flex-col items-center justify-end gap-1.5">
              <span className="whitespace-nowrap">{!hidden && amount > 0 ? tick(amount) : ''}</span>
              <span className={`w-8 rounded-[10px] ${active ? 'bg-brand' : 'bg-bar'}`} style={{ height: Math.max(3, (amount / largest) * 116) }} />
            </span>
            <span className="mt-1.5">{monthTick(item.month)}</span>
            {/* The year stands where it starts, so months of two years are not confused. */}
            <span className="h-4 text-[11px] font-normal text-muted">{index === 0 || item.month.endsWith('-01') ? item.month.slice(0, 4) : ''}</span>
          </li>
        )
      })}
    </ul>
  )
}

const ring = { size: 260, width: 47 }
const rest = { key: 'rest', color: '#8a9795' }

interface RingProps {
  items: CategoryTotal[]
  kind: Kind
  /** Called when the ring is dragged to the month before (-1) or after (1). */
  onSwipe?: (step: -1 | 1) => void
}

/** How a month divides into categories, with the total or the part under the pointer inside. */
export function CategoryRing({ items, kind, onSwipe }: RingProps) {
  const { t, shortFlow } = useLocale()
  const [picked, setPicked] = useState<string | null>(null)
  const swipe = useSwipe<HTMLElement>(onSwipe && ((step) => {
    setPicked(null)
    onSwipe(step)
  }))
  const { parts, small } = ringParts(items.map((item) => ({
    key: item.category_id ?? UNCATEGORIZED, name: item.name ?? t('common.uncategorized'), color: item.color, total: Number(item.total),
  })))
  const add = (sum: number, item: RingPart) => sum + item.total
  const slices = small.length > 0 ? [...parts, { ...rest, name: t('stats.other'), total: small.reduce(add, 0) }] : parts
  const whole = slices.reduce(add, 0)
  const percent = (total: number) => `${Math.round((total / whole) * 100)}%`
  const chosen = slices.find((item) => item.key === picked)
  const radius = (ring.size - ring.width) / 2
  const round = 2 * Math.PI * radius
  const gap = slices.length > 1 ? 3 : 0
  const starts = slices.map((_, index) => slices.slice(0, index).reduce(add, 0) / whole)
  return (
    <figure {...swipe} className={`flex flex-col items-center gap-3 ${onSwipe ? 'cursor-grab touch-pan-y select-none active:cursor-grabbing' : ''}`}>
      <div className="relative" style={{ width: ring.size, height: ring.size }}>
        <svg role="img" aria-label={slices.map((item) => `${item.name} ${percent(item.total)}`).join(', ')} viewBox={`0 0 ${ring.size} ${ring.size}`} fontSize={14} onPointerLeave={() => setPicked(null)}>
          {slices.map((item, index) => {
            const share = item.total / whole
            const start = starts[index] ?? 0
            const middle = (start + share / 2) * 2 * Math.PI - Math.PI / 2
            const color = item.key === rest.key ? rest.color : readable(item.color ?? '#5f6c78')
            const length = Math.max(1, share * round - gap)
            const dim = chosen !== undefined && chosen.key !== item.key
            return (
              <g key={item.key} onPointerMove={(event) => event.pointerType === 'mouse' && event.buttons === 0 && setPicked(item.key)} onClick={() => setPicked(item.key)}>
                <circle
                  cx={ring.size / 2} cy={ring.size / 2} r={radius} fill="none" stroke={color} strokeWidth={ring.width} opacity={dim ? 0.3 : 1}
                  pointerEvents="stroke" strokeDasharray={`${length} ${round - length}`} strokeDashoffset={-(start * round + gap / 2)}
                  transform={`rotate(-90 ${ring.size / 2} ${ring.size / 2})`}
                />
                {share >= 0.07 && (
                  <text
                    x={ring.size / 2 + Math.cos(middle) * radius} y={ring.size / 2 + Math.sin(middle) * radius} dy="0.35em" textAnchor="middle"
                    pointerEvents="none" className={`font-semibold ${dim ? 'fill-ink' : 'fill-white'}`}
                  >
                    {percent(item.total)}
                  </text>
                )}
              </g>
            )
          })}
        </svg>
        <figcaption className="pointer-events-none absolute inset-0 m-auto flex w-38 flex-col items-center justify-center text-center">
          <span className="max-w-full truncate text-sm text-muted">{chosen?.name ?? t(kind === 'income' ? 'tx.totalIncome' : 'tx.totalExpense')}</span>
          <span className={`font-semibold whitespace-nowrap ${kindClass(kind)} ${shortFlow(kind, whole).length > 13 ? 'text-base' : 'text-lg'}`}>{shortFlow(kind, chosen?.total ?? whole)}</span>
          {chosen && <span className="text-sm text-muted">{percent(chosen.total)}</span>}
        </figcaption>
      </div>
      {small.length > 0 && (
        <p className="flex items-baseline gap-2 text-center text-[13px] text-muted">
          <span className="size-2.5 shrink-0 rounded-[3px]" style={{ background: rest.color }} />
          {t('stats.otherList', { names: small.map((item) => item.name).join(', ') })}
        </p>
      )}
    </figure>
  )
}

const chart = { height: 310, top: 16, bottom: 54, left: 48 }

/** Rounds a scale up to 1, 2, 2.5 or 5 times a power of ten. */
function niceStep(value: number): number {
  const power = 10 ** Math.floor(Math.log10(Math.max(1, value)))
  return (([1, 2, 2.5, 5, 10].find((factor) => factor * power >= value) ?? 10) * power)
}

const slotWidth = 84

/**
 * Income and expense bars of every month with the net line, all on one axis. The months
 * scroll sideways while the axis stays; the chart starts at the latest month.
 */
export function FlowChart({ months, selected, onPick, onHover }: {
  months: MonthFlow[]
  selected: Month
  onPick: (month: Month) => void
  onHover?: (month: Month | null) => void
}) {
  const { brief, month: monthName, monthTick, money, signed, t } = useLocale()
  const scroller = useRef<HTMLDivElement>(null)
  const drag = useDragScroll<HTMLDivElement>()
  const [room, setRoom] = useState(0)
  useLayoutEffect(() => {
    const box = scroller.current
    if (!box) return
    const observer = new ResizeObserver(() => setRoom(box.clientWidth))
    observer.observe(box)
    return () => observer.disconnect()
  }, [])
  const slot = Math.max(slotWidth, room / Math.max(1, months.length))
  const width = slot * months.length
  useLayoutEffect(() => {
    if (scroller.current) scroller.current.scrollLeft = width
  }, [width])
  const values = months.flatMap((item) => [Number(item.income), Number(item.expense)])
  const net = months.map((item) => Number(item.net))
  const step = niceStep(Math.max(1, ...values) / 2)
  const max = Math.max(step * 2, ...values)
  const min = Math.min(0, ...net)
  const plot = chart.height - chart.top - chart.bottom
  const y = (value: number) => chart.top + ((max - value) / (max - min)) * plot
  const x = (index: number) => slot * index + slot / 2
  const bar = 16
  const ticks = [0, step, step * 2].filter((value) => value <= max)
  const bars = (item: MonthFlow, index: number) =>
    ([['income', -bar - 1, 'fill-income'], ['expense', 1, 'fill-expense']] as const).map(([name, offset, color]) => {
      const value = Number(item[name])
      const height = y(0) - y(value)
      if (value <= 0) return null
      const radius = Math.min(4, height)
      const left = x(index) + offset
      // Rounded at the top only, so bars stand on the axis.
      return <path key={name} className={color} d={`M${left} ${y(0)}v${-height + radius}q0 ${-radius} ${radius} ${-radius}h${bar - 2 * radius}q${radius} 0 ${radius} ${radius}v${height - radius}z`} />
    })
  const line = net.map((value, index) => `${x(index)},${y(value)}`).join(' ')
  return (
    <div className="flex">
      <svg aria-hidden="true" width={chart.left} height={chart.height} fontSize={12} className="shrink-0">
        {ticks.map((value) => <text key={value} x={0} y={y(value) + 4} className="fill-muted">{brief(value)}</text>)}
      </svg>
      <div ref={scroller} {...drag} onPointerLeave={() => onHover?.(null)} className="min-w-0 flex-1 cursor-grab touch-pan-x overflow-x-auto pb-1 select-none [scrollbar-color:#7fa39e_#d9e3e1] [scrollbar-width:thin] active:cursor-grabbing">
        <svg width={width} height={chart.height} className="block" fontSize={12}>
          {months.map((item, index) => item.month === selected && (
            <rect key={item.month} x={x(index) - slot / 2} y={0} width={slot} height={chart.height} rx={16} className="fill-white" />
          ))}
          {ticks.map((value) => <line key={value} x1={0} x2={width} y1={y(value)} y2={y(value)} className="stroke-[#d5dedc]" />)}
          {months.map((item, index) => <g key={item.month}>{bars(item, index)}</g>)}
          <polyline points={line} fill="none" strokeWidth={5} strokeLinejoin="round" className="stroke-white" />
          <polyline points={line} fill="none" strokeWidth={2} strokeLinejoin="round" className="stroke-ink" />
          {months.map((item, index) => (
            <g key={item.month}>
              <circle cx={x(index)} cy={y(Number(item.net))} r={4} strokeWidth={2} className="fill-ink stroke-white" />
              <text x={x(index)} y={chart.height - 26} textAnchor="middle" className={item.month === selected ? 'fill-ink font-semibold' : 'fill-muted'}>{monthTick(item.month)}</text>
              {/* The year stands where it starts, so months of two years are not confused. */}
              {(index === 0 || item.month.endsWith('-01')) && <text x={x(index)} y={chart.height - 10} textAnchor="middle" fontSize={11} className="fill-muted">{item.month.slice(0, 4)}</text>}
              <rect
                x={x(index) - slot / 2} y={0} width={slot} height={chart.height} fill="transparent"
                role="button" tabIndex={0} aria-pressed={item.month === selected}
                aria-label={`${monthName(item.month)}: ${t('common.income')} ${money(item.income)}, ${t('common.expense')} ${money(item.expense)}, ${t('common.cashFlow')} ${signed(item.net)}`}
                onClick={() => onPick(item.month)}
                onPointerEnter={(event) => event.pointerType === 'mouse' && onHover?.(item.month)}
                onKeyDown={(event) => {
                  if (event.key === 'Enter' || event.key === ' ') {
                    event.preventDefault()
                    onPick(item.month)
                  }
                }}
              />
            </g>
          ))}
        </svg>
      </div>
    </div>
  )
}

/** Spending of this month day by day, the expected rest as a dotted line, and the month before as a level. */
export function ForecastChart({ daily, days, forecast, previous, previousName }: { daily: number[]; days: number; forecast: number; previous: number; previousName: string }) {
  const { t } = useLocale()
  const size = { width: 350, height: 150, left: 9, right: 14, top: 22, bottom: 24 }
  const max = Math.max(1, forecast, previous, ...daily)
  const x = (day: number) => size.left + ((day - 1) / Math.max(1, days - 1)) * (size.width - size.left - size.right)
  const y = (value: number) => size.top + (1 - value / max) * (size.height - size.top - size.bottom)
  const today = daily.length
  const spent = daily.at(-1) ?? 0
  const points = daily.map((value, index) => `${x(index + 1)} ${y(value)}`)
  const floor = y(0)
  return (
    <svg aria-hidden="true" viewBox={`0 0 ${size.width} ${size.height}`} className="mt-1 block w-full" fontSize={12}>
      <path d={`M${x(1)} ${floor}L${points.join('L')}L${x(today)} ${floor}z`} className="fill-soft" />
      <line x1={size.left} x2={size.width - size.right} y1={floor} y2={floor} className="stroke-rail" />
      {previous > 0 && (
        <>
          <line x1={size.left} x2={size.width - size.right} y1={y(previous)} y2={y(previous)} strokeWidth={1.5} strokeDasharray="3 4" className="stroke-muted" />
          <text x={size.left} y={y(previous) - 7} className="fill-muted">{previousName}</text>
        </>
      )}
      <path d={`M${points.join('L')}`} fill="none" strokeWidth={2.5} strokeLinejoin="round" strokeLinecap="round" className="stroke-brand" />
      {today < days && <line x1={x(today)} y1={y(spent)} x2={x(days)} y2={y(forecast)} strokeWidth={2.5} strokeDasharray="2 6" strokeLinecap="round" className="stroke-brand" />}
      <circle cx={x(today)} cy={y(spent)} r={5} strokeWidth={2} className="fill-brand stroke-white" />
      {today < days && <circle cx={x(days)} cy={y(forecast)} r={5} strokeWidth={2.5} className="fill-white stroke-brand" />}
      {today > 5 && <text x={size.left} y={size.height - 4} textAnchor="middle" className="fill-muted">1</text>}
      <text x={Math.min(x(today), size.width - 70)} y={size.height - 4} textAnchor={today > 5 ? 'middle' : 'start'} className="fill-muted">{t('common.today')}</text>
      {days - today > 0 && <text x={size.width - size.right} y={size.height - 4} textAnchor="middle" className="fill-muted">{days}</text>}
    </svg>
  )
}
