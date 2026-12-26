import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { useCashFlow, useCategoryStats } from '../../api/queries.ts'
import type { Kind } from '../../api/types.ts'
import { kindClass, signClass } from '../../lib/color.ts'
import { addMonths, monthOf, type Month } from '../../lib/dates.ts'
import { useLocale } from '../../lib/locale.ts'
import { CategoryBars, CategoryRing, FlowChart } from '../../ui/charts.tsx'
import { IconButton, Segmented } from '../../ui/controls.tsx'
import { Card, Empty, Load, PageHeader } from '../../ui/layout.tsx'
import { MonthPicker } from '../../ui/MonthPicker.tsx'
import { useKindOptions } from '../../ui/options.tsx'

/** Cash flow over time, and spending or income by category for the chosen month. */
export function StatsPage() {
  const { t, today, money, flow: signedFlow, month: monthName } = useLocale()
  const navigate = useNavigate()
  const kinds = useKindOptions()
  const [kind, setKind] = useState<Kind>('expense')
  const [month, setMonth] = useState(monthOf(today))
  // The chart shows the numbers of the month under the pointer without changing the page.
  const [hovered, setHovered] = useState<Month | null>(null)
  const flow = useCashFlow()
  const categories = useCategoryStats(month, kind)
  const shown = hovered ?? month
  const numbers = flow.data?.months.find((item) => item.month === shown)
  const legend = [
    [t('common.income'), 'size-2.5 rounded-[3px] bg-income', numbers && signedFlow('income', numbers.income), kindClass('income')],
    [t('common.expense'), 'size-2.5 rounded-[3px] bg-expense', numbers && signedFlow('expense', numbers.expense), kindClass('expense')],
    [t('common.cashFlow'), 'h-0.5 w-3.5 bg-ink', numbers && money(numbers.net), numbers && Number(numbers.net) < 0 ? signClass(numbers.net) : ''],
  ]
  const first = flow.data?.months[0]?.month ?? month
  const last = monthOf(today)
  const go = (step: -1 | 1) => {
    const next = addMonths(month, step)
    if (next >= first && next <= last) setMonth(next)
  }
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={t('nav.stats')} />
      <Load query={flow} heights={[430]}>
        {({ months }) => (
          <Card className="p-5">
            <div className="mb-4 flex flex-wrap items-end justify-between gap-x-10 gap-y-3">
              <h2 className="text-lg font-semibold">{monthName(shown)}</h2>
              <div className="flex flex-wrap gap-x-10 gap-y-2">
                {legend.map(([label, mark, value, color]) => (
                  <div key={label}>
                    <div className="flex items-center gap-2 text-sm text-muted"><span className={mark} />{label}</div>
                    <div className={`text-lg leading-tight font-semibold ${color}`}>{value ?? '–'}</div>
                  </div>
                ))}
              </div>
            </div>
            <FlowChart months={months} selected={month} onPick={setMonth} onHover={setHovered} />
          </Card>
        )}
      </Load>
      <section>
        <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-base font-semibold">{t(kind === 'expense' ? 'stats.byExpense' : 'stats.byIncome')}</h2>
          <div className="flex flex-wrap items-center gap-2">
            <Segmented label={t('tx.kind')} options={kinds} value={kind} onChange={setKind} />
            <div className="flex items-center">
              <IconButton icon={ChevronLeft} label={t('common.previousMonth')} disabled={month <= first} onClick={() => go(-1)} />
              <MonthPicker value={month} onChange={setMonth} className="px-2! hover:bg-soft" />
              <IconButton icon={ChevronRight} label={t('common.nextMonth')} disabled={month >= last} onClick={() => go(1)} />
            </div>
          </div>
        </div>
        <Load query={categories} heights={[320]}>
          {({ items }) => (
            <Card className="px-5 py-3">
              {items.length > 0 ? (
                <div className="grid items-center gap-x-8 gap-y-4 lg:grid-cols-[minmax(260px,5fr)_8fr]">
                  {items.some((item) => Number(item.total) > 0) ? <div className="py-3"><CategoryRing key={`${month}${kind}`} items={items} kind={kind} onSwipe={go} /></div> : <Empty text={t('stats.none')} />}
                  <CategoryBars items={items} onPick={(id) => navigate(`/categories/${id}?month=${month}&kind=${kind}`)} />
                </div>
              ) : <Empty text={t('stats.none')} />}
            </Card>
          )}
        </Load>
      </section>
    </div>
  )
}
