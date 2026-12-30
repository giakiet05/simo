import { Download, Pencil, Search, SlidersHorizontal, X } from 'lucide-react'
import { Fragment, useDeferredValue, useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { api } from '../../api/client.ts'
import { useTransactions, type TransactionFilter } from '../../api/queries.ts'
import type { Transaction } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { amountSize } from '../../lib/color.ts'
import { monthOf, monthRange, periodOf, periodRange, periods, type Period } from '../../lib/dates.ts'
import { downloadExport } from '../../lib/download.ts'
import { useLocale } from '../../lib/locale.ts'
import { ask } from '../../ui/confirm.ts'
import { Button, IconButton } from '../../ui/controls.tsx'
import { AmountField, DateField, Select, useAmount } from '../../ui/fields.tsx'
import { Tile } from '../../ui/Glyph.tsx'
import { Empty, Load, PageHeader } from '../../ui/layout.tsx'
import { Modal } from '../../ui/Modal.tsx'
import { MonthPicker } from '../../ui/MonthPicker.tsx'
import { useChoices, useKindOptions } from '../../ui/options.tsx'
import { showToast } from '../../ui/toast.ts'
import { TransactionForm } from './TransactionForm.tsx'
import { describeTransaction, WalletNames } from './TransactionRows.tsx'

const chip = 'h-12 rounded-[18px] border-0 bg-card px-4 text-sm font-medium hover:bg-soft'
const names = ['month', 'from', 'to', 'kind', 'wallet_id', 'category_id', 'min_amount', 'max_amount', 'q'] as const

/**
 * The transaction table: search, filters, selection and export. Filters live in the address:
 * a month chosen by hand as month, every other period as from and to.
 */
export function TransactionsPage() {
  const locale = useLocale()
  const { t, today, date, month, monthName } = locale
  const [params, setParams] = useSearchParams()
  const [search, setSearch] = useState(params.get('q') ?? '')
  const [editing, setEditing] = useState<Transaction | null>(null)
  const [filtering, setFiltering] = useState<'dates' | 'amounts' | null>(null)
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set())
  const { run, pending } = useAction()
  const { wallets, categories } = useChoices()
  const kinds = useKindOptions()

  const filter: TransactionFilter = {}
  for (const name of names) if (params.get(name)) filter[name] = params.get(name) ?? undefined
  filter.q = useDeferredValue(search.trim()) || undefined
  const query = useTransactions(filter)
  const items = query.data?.pages.flatMap((page) => page.data.items) ?? []
  const pages = query.data?.pages.map((page) => page.data) ?? []
  const monthTotals = new Map(pages.flatMap((page) => page.months.map((total) => [total.month, total])))
  const yearTotals = new Map(pages.flatMap((page) => page.years.map((total) => [String(total.year), total])))
  const chosen = items.filter((item) => selected.has(item.id))

  const change = (values: TransactionFilter) => {
    const next = new URLSearchParams(params)
    for (const [name, value] of Object.entries(values)) {
      if (typeof value === 'string' && value) next.set(name, value)
      else next.delete(name)
    }
    setSelected(new Set())
    setParams(next, { replace: true })
  }
  const exportCsv = async () => {
    const range = filter.month ? monthRange(filter.month) : { from: filter.from, to: filter.to }
    try {
      await downloadExport('csv', range.from, range.to)
      showToast({ kind: 'ok', text: t('settings.exported', { format: 'CSV' }) })
    } catch {
      showToast({ kind: 'error', text: t('settings.exportFailed') })
    }
  }
  const update = async (set: Record<string, string | null>) => {
    const ids = chosen.map((item) => item.id)
    if (await run(() => api.post('/transactions/bulk-update', { ids, set }), { done: t('tx.updatedMany', { count: ids.length }) })) setSelected(new Set())
  }
  const remove = async () => {
    const ids = chosen.map((item) => item.id)
    if (!(await ask({ title: t('tx.deleteManyAsk', { count: ids.length }), yes: t('common.delete') }))) return
    if (await run(() => api.post('/transactions/bulk-delete', { ids }), { done: t('tx.deletedMany', { count: ids.length }) })) setSelected(new Set())
  }
  const toggle = (id: string) => {
    const next = new Set(selected)
    if (!next.delete(id)) next.add(id)
    setSelected(next)
  }
  // Only categories that fit every selected transaction can be applied.
  const moving = chosen.some((item) => item.kind === 'transfer')
  const categoryKind = (kind?: string) => (kind === 'refund' ? 'expense' : kind)
  const selectedKind = chosen.every((item) => categoryKind(item.kind) === categoryKind(chosen[0]?.kind)) ? categoryKind(chosen[0]?.kind) : undefined
  const ranged = Boolean(filter.from ?? filter.to)
  const period = filter.month ? 'pickMonth' : ranged ? (periodOf(filter.from, filter.to, today) ?? 'custom') : 'anyTime'
  const byAmount = Boolean(filter.min_amount ?? filter.max_amount)
  const summary = query.data?.pages[0]?.data.summary
  const narrowed = names.some((name) => filter[name])
  const pickPeriod = (value: string) => {
    if (value === 'custom') setFiltering('dates')
    else if (value === 'pickMonth') change({ from: '', to: '', month: monthOf(today) })
    else change({ month: '', from: '', to: '', ...(value === 'anyTime' ? {} : periodRange(value as Period, today)) })
  }

  return (
    <div className="flex flex-col gap-4">
      <PageHeader title={t('nav.transactions')}>
        {narrowed && summary && summary.count > 0 && (
          <div className="mr-3 flex flex-wrap items-baseline gap-x-3 text-sm">
            <span className="text-muted">{t('tx.results')}</span>
            {/* Transfers add up to nothing, so they are counted. */}
            {Number(summary.income) || Number(summary.expense) ? <Totals {...summary} /> : <span className="font-semibold">{t('tx.count', { count: summary.count })}</span>}
          </div>
        )}
        <Button kind="soft" icon={Download} onClick={exportCsv}>{t('tx.exportCsv')}</Button>
      </PageHeader>

      {chosen.length > 0 ? (
        <div className="flex min-h-12 flex-wrap items-center gap-2">
          <span role="status" className="mr-auto font-semibold">{t('tx.selected', { count: chosen.length })}</span>
          {selectedKind && !moving && (
            <Select label={t('tx.setCategory')} value="" onChange={(id) => update({ category_id: id === 'none' ? null : id })} className={chip}>
              <option value="" disabled hidden>{t('tx.setCategory')}</option>
              <option value="none">{t('common.uncategorized')}</option>
              {categories.filter((category) => category.kind === selectedKind).map((category) => <option key={category.id} value={category.id}>{category.name}</option>)}
            </Select>
          )}
          {/* A transfer has two wallets, so there is no single one to change. */}
          {!moving && (
            <Select label={t('tx.setWallet')} value="" onChange={(id) => update({ wallet_id: id })} className={chip}>
              <option value="" disabled hidden>{t('tx.setWallet')}</option>
              {wallets.map((wallet) => <option key={wallet.id} value={wallet.id}>{wallet.name}</option>)}
            </Select>
          )}
          <SetDate onPick={(occurred_on) => update({ occurred_on })} />
          <Button kind="danger" className="h-12" disabled={pending} onClick={remove}>{t('common.delete')}</Button>
          <Button kind="soft" className="h-12" onClick={() => setSelected(new Set())}>{t('tx.unselect')}</Button>
        </div>
      ) : (
        <div className="flex flex-wrap gap-2">
          <label className={`flex min-w-44 flex-1 items-center gap-3 ${chip} has-focus-visible:outline-3 has-focus-visible:outline-brand`}>
            <Search aria-hidden="true" size={17} className="text-muted" />
            <input type="search" aria-label={t('tx.search')} placeholder={t('tx.search')} value={search} onChange={(event) => setSearch(event.target.value)} className="min-w-0 flex-1 bg-transparent outline-none placeholder:text-muted" />
          </label>
          <Select label={t('tx.time')} value={period} onChange={pickPeriod} className={chip}>
            {(['anyTime', ...periods.slice(0, 4), 'pickMonth', ...periods.slice(4)] as const).map((value) => <option key={value} value={value}>{t(`tx.${value}`)}</option>)}
            {/* The chosen days replace the word, so the row always tells what is shown. */}
            <option value="custom">{period === 'custom' ? `${filter.from ? date(filter.from) : ''} – ${filter.to ? date(filter.to) : ''}` : t('tx.custom')}</option>
          </Select>
          {filter.month && <MonthPicker value={filter.month} onChange={(value) => change({ month: value })} className="h-12 bg-card hover:bg-soft" />}
          <Select label={t('tx.kind')} value={filter.kind ?? ''} onChange={(kind) => change({ kind, category_id: '' })} className={chip}>
            <option value="">{t('tx.anyKind')}</option>
            {kinds.map((kind) => <option key={kind.value} value={kind.value}>{kind.label}</option>)}
            <option value="refund">{t('common.refund')}</option>
            <option value="transfer">{t('common.transfer')}</option>
          </Select>
          <Select label={t('common.wallet')} value={filter.wallet_id ?? ''} onChange={(id) => change({ wallet_id: id })} className={chip}>
            <option value="">{t('tx.anyWallet')}</option>
            {wallets.map((wallet) => <option key={wallet.id} value={wallet.id}>{wallet.name}</option>)}
          </Select>
          <Select label={t('common.category')} value={filter.category_id ?? ''} onChange={(id) => change({ category_id: id })} className={chip}>
            <option value="">{t('tx.anyCategory')}</option>
            {categories.filter((category) => !filter.kind || category.kind === categoryKind(filter.kind)).map((category) => <option key={category.id} value={category.id}>{category.name}</option>)}
            <option value="none">{t('common.uncategorized')}</option>
          </Select>
          <button type="button" aria-label={t('tx.filter')} title={t('tx.filter')} aria-pressed={byAmount} onClick={() => setFiltering('amounts')} className={`flex items-center gap-2 ${chip} ${byAmount ? 'bg-soft! font-semibold text-brand' : ''}`}>
            <SlidersHorizontal aria-hidden="true" size={18} />
          </button>
        </div>
      )}

      <Load query={{ ...query, data: query.data && items }} heights={[420]}>
        {(rows) =>
          rows.length === 0 ? (
            <Empty text={t(narrowed ? 'tx.noneFound' : 'tx.none')} />
          ) : (
            <>
              <table className="w-full table-fixed border-collapse text-[15px] max-sm:block">
                <thead className="max-sm:hidden">
                  <tr className="h-11 border-b border-line text-left text-sm text-muted *:font-medium">
                    <th className="w-12 pl-1"><Check label={t('tx.selectAll')} checked={items.length > 0 && chosen.length === items.length} onChange={() => setSelected(chosen.length === items.length ? new Set() : new Set(items.map((item) => item.id)))} /></th>
                    <th className="w-22">{t('common.date')}</th>
                    <th>{t('common.content')}</th>
                    <th className="w-[14%] max-lg:hidden">{t('common.category')}</th>
                    <th className="w-[25%] max-md:hidden">{t('common.wallet')}</th>
                    <th className="w-36 text-right!">{t('common.amount')}</th>
                    <th className="w-12"><span className="sr-only">{t('common.edit')}</span></th>
                  </tr>
                </thead>
                <tbody className="max-sm:block">
                  {rows.map((item, index) => {
                    const itemMonth = monthOf(item.occurred_on)
                    const year = itemMonth.slice(0, 4)
                    // The year stands above the rows, so the day leaves it out.
                    const day = `${Number(item.occurred_on.slice(8))}/${Number(item.occurred_on.slice(5, 7))}`
                    const above = rows[index - 1]?.occurred_on ?? ''
                    const look = describeTransaction(item, locale)
                    const { title } = look
                    return (
                      <Fragment key={item.id}>
                      {!above.startsWith(year) && <PeriodRow year title={year} totals={yearTotals.get(year)} />}
                      {!above.startsWith(itemMonth) && <PeriodRow title={monthName(itemMonth)} label={month(itemMonth)} totals={monthTotals.get(itemMonth)} />}
                      <tr className={`h-14 border-b border-line max-sm:flex max-sm:h-auto max-sm:min-h-14 max-sm:items-center max-sm:py-2 ${selected.has(item.id) ? 'bg-soft/60' : ''}`}>
                        <td className="pl-1 max-sm:w-11"><Check label={t('tx.selectOne', { name: title })} checked={selected.has(item.id)} onChange={() => toggle(item.id)} /></td>
                        <td className="whitespace-nowrap max-sm:hidden">{day}</td>
                        <td className="min-w-0 pr-3 max-sm:flex-1">
                          <span className="flex items-center gap-3">
                            <Tile icon={look.icon} color={look.color} size={36} />
                            <span className="min-w-0">
                              <span className="line-clamp-2 leading-snug font-medium wrap-anywhere">{title}</span>
                              <span className="block text-[13px] text-muted sm:hidden">{day}</span>
                            </span>
                          </span>
                        </td>
                        <td className="truncate pr-3 max-lg:hidden">{look.kind}</td>
                        <td className="max-md:hidden"><span className="block py-1 pr-3"><WalletNames item={item} size={16} /></span></td>
                        <td className={`text-right font-medium whitespace-nowrap ${amountSize(look.amount)} ${look.amountClass}`}>{look.amount}</td>
                        <td><IconButton icon={Pencil} size={18} label={`${t('common.edit')} ${title}`} onClick={() => setEditing(item)} /></td>
                      </tr>
                      </Fragment>
                    )
                  })}
                </tbody>
              </table>
              <LoadMore query={query} />
            </>
          )
        }
      </Load>
      {editing && <TransactionForm transaction={editing} onClose={() => setEditing(null)} />}
      {filtering && <FilterDialog filter={filter} dates={filtering === 'dates'} onApply={(values) => { change(values); setFiltering(null) }} onClose={() => setFiltering(null)} />}
    </div>
  )
}

const colors = { expense: ['text-expense', 'text-loss-ink'], income: ['text-income', 'text-gain-ink'] }

interface Sums {
  income: string
  expense: string
}

/** Spending in red and income in green. A side without money is left out. tinted fits a colored background. */
function Totals({ tinted, ...sums }: Sums & { tinted?: boolean }) {
  const { shortFlow } = useLocale()
  const sides = (['expense', 'income'] as const).filter((kind) => Number(sums[kind]) !== 0)
  return sides.map((kind) => <span key={kind} className={`font-semibold whitespace-nowrap ${colors[kind][tinted ? 1 : 0]}`}>{shortFlow(kind, sums[kind])}</span>)
}

/** The title of a month or year across the table, with what it adds up to. */
function PeriodRow({ title, label, totals, year = false }: { title: string; label?: string; totals?: Sums; year?: boolean }) {
  return (
    <tr className={`relative max-sm:block ${year ? 'h-20' : 'h-19'}`}>
      {/* Some columns hide on small screens, so the title is laid over the row instead of spanning a fixed number of them. */}
      <th scope="rowgroup" colSpan={5} aria-label={label} className="p-0 max-sm:block">
        <span className={`absolute inset-x-0 flex flex-col items-center justify-center inset-y-2 rounded-[20px] ${year ? 'bg-year' : 'bg-month'}`}>
          <span className={`leading-snug font-semibold ${year ? 'text-lg' : 'text-base'}`}>{title}</span>
          <span className="flex gap-4 text-sm">{totals && <Totals {...totals} tinted />}</span>
        </span>
      </th>
    </tr>
  )
}

function Check({ label, checked, onChange }: { label: string; checked: boolean; onChange: () => void }) {
  return (
    <label className="flex size-11 items-center justify-center">
      <input type="checkbox" aria-label={label} checked={checked} onChange={onChange} className="size-4.5 accent-brand" />
    </label>
  )
}

/** Opens the browser's calendar straight from a chip. */
function SetDate({ onPick }: { onPick: (day: string) => void }) {
  const { t, today } = useLocale()
  const ref = useRef<HTMLInputElement>(null)
  return (
    <span className="relative">
      <button type="button" className={chip} onClick={() => ref.current?.showPicker()}>{t('tx.setDate')}</button>
      <input ref={ref} type="date" tabIndex={-1} aria-hidden="true" defaultValue={today} onChange={(event) => event.target.value && onPick(event.target.value)} className="pointer-events-none absolute inset-0 -z-10 opacity-0" />
    </span>
  )
}

/** Loads the next page when the end of the list comes into view. */
export function LoadMore({ query }: { query: { hasNextPage: boolean; isFetchingNextPage: boolean; fetchNextPage: () => unknown } }) {
  const { t } = useLocale()
  const ref = useRef<HTMLButtonElement>(null)
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = query
  useEffect(() => {
    const element = ref.current
    if (!element || isFetchingNextPage) return
    const observer = new IntersectionObserver(([entry]) => entry?.isIntersecting && fetchNextPage(), { rootMargin: '400px' })
    observer.observe(element)
    return () => observer.disconnect()
  }, [hasNextPage, isFetchingNextPage, fetchNextPage])
  if (!hasNextPage) return null
  return (
    <button ref={ref} type="button" disabled={isFetchingNextPage} onClick={() => fetchNextPage()} className="min-h-11 w-full rounded-2xl text-sm font-semibold text-brand hover:bg-soft">
      {t(isFetchingNextPage ? 'common.loading' : 'common.more')}
    </button>
  )
}

/** Dates and amounts, which do not fit in the filter row. */
function FilterDialog({ filter, dates, onApply, onClose }: { filter: TransactionFilter; dates: boolean; onApply: (filter: TransactionFilter) => void; onClose: () => void }) {
  const { t, today } = useLocale()
  // The days only count when they were asked for, so setting an amount keeps the chosen period.
  const [ranged, setRanged] = useState(dates)
  const month = monthRange(filter.month ?? monthOf(today))
  const [from, setFrom] = useState(filter.from ?? month.from)
  const [to, setTo] = useState(filter.to ?? month.to)
  const min = useAmount(filter.min_amount)
  const max = useAmount(filter.max_amount)
  const apply = () => {
    if (ranged && from > to) return showToast({ kind: 'error', text: t('err.dateOrder') })
    onApply({
      ...(ranged ? { from, to, month: '' } : {}),
      min_amount: min.amount ?? '', max_amount: max.amount ?? '',
    })
  }
  return (
    <Modal
      title={t('tx.filter')}
      width={460}
      onClose={onClose}
      onSubmit={apply}
      footer={
        <>
          <Button kind="soft" size="large" icon={X} onClick={() => onApply({ from: '', to: '', month: '', min_amount: '', max_amount: '' })}>{t('tx.filterReset')}</Button>
          <Button type="submit" size="large">{t('tx.filterApply')}</Button>
        </>
      }
    >
      <div className="grid grid-cols-2 gap-x-3 gap-y-4">
        <DateField label={t('common.from')} value={from} onChange={(day) => { setFrom(day); setRanged(true) }} />
        <DateField label={t('common.to')} value={to} onChange={(day) => { setTo(day); setRanged(true) }} />
        <AmountField label={`${t('common.amount')}, ${t('common.from').toLowerCase()}`} state={min} />
        <AmountField label={`${t('common.amount')}, ${t('common.to').toLowerCase()}`} state={max} placeholder="" />
      </div>
    </Modal>
  )
}
