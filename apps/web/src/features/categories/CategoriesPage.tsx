import { Plus } from 'lucide-react'
import { useState } from 'react'
import { useNavigate, useParams, useSearchParams } from 'react-router'
import { api } from '../../api/client.ts'
import { useCategories, useCategoryStats, useTransactions, type TransactionFilter } from '../../api/queries.ts'
import type { Category, Kind, Look } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { amountSize, kindClass } from '../../lib/color.ts'
import { monthOf } from '../../lib/dates.ts'
import { useLocale } from '../../lib/locale.ts'
import { newId } from '../../lib/uuid.ts'
import { CategoryMeter, UNCATEGORIZED } from '../../ui/charts.tsx'
import { Choice, Columns } from '../../ui/Columns.tsx'
import { ask } from '../../ui/confirm.ts'
import { Button, DeleteButton, EditButton, Segmented } from '../../ui/controls.tsx'
import { AmountField, useAmount } from '../../ui/fields.tsx'
import { Tile } from '../../ui/Glyph.tsx'
import { Card, Empty, Load, PageHeader, Panel } from '../../ui/layout.tsx'
import { LookFields, NameField } from '../../ui/LookField.tsx'
import { LimitUse } from '../../ui/limit.tsx'
import { Modal } from '../../ui/Modal.tsx'
import { MonthPicker } from '../../ui/MonthPicker.tsx'
import { useKindOptions } from '../../ui/options.tsx'
import { Sortable } from '../../ui/Sortable.tsx'
import { showToast } from '../../ui/toast.ts'
import { TransactionForm } from '../transactions/TransactionForm.tsx'
import { TransactionRows } from '../transactions/TransactionRows.tsx'
import { QuickEntries } from './QuickEntries.tsx'
import { LoadMore } from '../transactions/TransactionsPage.tsx'

/**
 * Categories with their monthly limits on the left, the selected one on the right. The
 * hidden category of entries without one is not listed; charts link to it.
 */
export function CategoriesPage() {
  const { t, today } = useLocale()
  const { id } = useParams()
  const [params, setParams] = useSearchParams()
  const month = params.get('month') ?? monthOf(today)
  const categories = useCategories(month)
  const [form, setForm] = useState<{ category?: Category } | null>(null)
  const hiddenKind: Kind = params.get('kind') === 'income' ? 'income' : 'expense'
  const suffix = month === monthOf(today) ? '' : `?month=${month}`
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={t('nav.categories')}>
        <MonthPicker value={month} onChange={(next) => setParams((before) => ({ ...Object.fromEntries(before), month: next }), { replace: true })} />
        <Button icon={Plus} onClick={() => setForm({})}>{t('category.add')}</Button>
      </PageHeader>
      <Load query={categories} heights={[480]}>
        {({ items }) => {
          const hidden = id === UNCATEGORIZED
          const selected = hidden ? undefined : (items.find((category) => category.id === id) ?? items[0])
          if (!selected && !hidden) return <Empty text={t('common.empty')} />
          return (
            <Columns
              list={(['expense', 'income'] as const).map((kind) => <CategoryList key={kind} kind={kind} items={items.filter((category) => category.kind === kind)} selected={selected?.id} suffix={suffix} />)}
              detail={
                <div className="flex flex-col gap-4">
                  {selected ? <CategoryPanel key={selected.id} category={selected} month={month} onEdit={() => setForm({ category: selected })} /> : <UncategorizedPanel kind={hiddenKind} month={month} />}
                  <QuickEntries />
                </div>
              }
            />
          )
        }}
      </Load>
      {form && <CategoryForm category={form.category} onClose={() => setForm(null)} />}
    </div>
  )
}

/** Categories of one kind in the order the user chose, which every picker follows. */
function CategoryList({ kind, items, selected, suffix }: { kind: Kind; items: Category[]; selected?: string; suffix: string }) {
  const { t, money } = useLocale()
  const navigate = useNavigate()
  const { run } = useAction()
  const scale = Math.max(...items.map((category) => Number(category.total)))
  const sort = async (ids: string[]) => (await run(() => api.put<unknown>('/categories/order', { kind, ids }))) !== undefined
  return (
    <section>
      <h2 className="mb-2 text-base font-semibold">{t(kind === 'expense' ? 'common.expense' : 'common.income')}</h2>
      <Card className="p-1.5">
        <Sortable items={items} onSort={sort}>
          {(category) => (
            <Choice selected={category.id === selected} onClick={() => navigate(`/categories/${category.id}${suffix}`)}>
              <span className={`flex min-w-0 flex-1 gap-3 py-2.5 pr-9 ${kind === 'expense' ? 'items-start' : 'items-center'}`}>
                <Tile icon={category.icon} color={category.color} />
                {kind === 'expense' ? (
                  <CategoryMeter name={category.name} total={category.total} limit={category.limit} scale={scale} />
                ) : (
                  <><span className="min-w-0 flex-1 truncate font-medium">{category.name}</span><span className={`font-medium whitespace-nowrap ${amountSize(money(category.total))}`}>{money(category.total)}</span></>
                )}
              </span>
            </Choice>
          )}
        </Sortable>
      </Card>
    </section>
  )
}

function CategoryPanel({ category, month, onEdit }: { category: Category; month: string; onEdit: () => void }) {
  const { t } = useLocale()
  const navigate = useNavigate()
  const { run } = useAction()
  const remove = async () => {
    if (!(await ask({ title: t('category.deleteAsk', { name: category.name }), text: t('category.deleteText'), yes: t('common.delete') }))) return
    if (await run(() => api.delete(`/categories/${category.id}`), { done: t('category.deleted') })) navigate('/categories')
  }
  return (
    <Panel>
      <div className="flex items-center gap-3">
        <Tile icon={category.icon} color={category.color} size={42} />
        <h2 className="min-w-0 flex-1 truncate text-lg font-semibold">{category.name}</h2>
        <EditButton label={t('category.edit')} onClick={onEdit} />
        <DeleteButton label={t('common.delete')} onClick={remove} />
      </div>
      <MonthFigure kind={category.kind} total={category.total} month={month} />
      {category.limit !== null && <div className="mt-3"><LimitUse total={category.total} limit={category.limit} large /></div>}
      <AddHere kind={category.kind} category_id={category.id} />
      <CategoryHistory filter={{ month, category_id: category.id }} />
    </Panel>
  )
}

/** Entries without a category. They can be looked at, but there is nothing to edit or delete. */
function UncategorizedPanel({ kind, month }: { kind: Kind; month: string }) {
  const { t } = useLocale()
  const stats = useCategoryStats(month, kind)
  return (
    <Panel>
      <div className="flex items-center gap-3">
        <Tile icon={null} color={null} size={42} />
        <h2 className="min-w-0 flex-1 truncate text-lg font-semibold">{t('common.uncategorized')}</h2>
      </div>
      <MonthFigure kind={kind} total={stats.data?.items.find((item) => item.category_id === null)?.total ?? '0'} month={month} />
      <AddHere kind={kind} />
      <CategoryHistory filter={{ month, kind, category_id: UNCATEGORIZED }} />
    </Panel>
  )
}

/** Adds a transaction with this category already chosen. */
function AddHere(preset: { kind: Kind; category_id?: string }) {
  const { t } = useLocale()
  const [open, setOpen] = useState(false)
  return (
    <>
      <div className="mt-4 flex *:flex-1"><Button size="large" icon={Plus} onClick={() => setOpen(true)}>{t('tx.add')}</Button></div>
      {open && <TransactionForm preset={preset} onClose={() => setOpen(false)} />}
    </>
  )
}

function MonthFigure({ kind, total, month }: { kind: Kind; total: string; month: string }) {
  const { t, flow, monthInline } = useLocale()
  return (
    <>
      <div className="mt-4 text-sm text-muted">{t(kind === 'expense' ? 'category.spentIn' : 'category.earnedIn', { month: monthInline(month) })}</div>
      <div className={`text-[28px] leading-tight font-semibold tracking-tight ${kindClass(kind)}`}>{flow(kind, total)}</div>
    </>
  )
}

function CategoryHistory({ filter }: { filter: TransactionFilter }) {
  const { t } = useLocale()
  const history = useTransactions(filter)
  return (
    <>
      <h3 className="mt-5 mb-1 font-semibold">{t('common.history')}</h3>
      <Load query={{ ...history, data: history.data?.pages.flatMap((page) => page.data.items) }} heights={[240]}>
        {(items) => (items.length === 0 ? <Empty text={t('tx.none')} /> : <div className="lg:max-h-[calc(100dvh-22rem)] lg:min-h-60 lg:overflow-y-auto lg:pr-2"><TransactionRows items={items} /><LoadMore query={history} /></div>)}
      </Load>
    </>
  )
}

/** Adds or edits a category. A limit always applies from the current month on. */
function CategoryForm({ category, onClose }: { category?: Category; onClose: () => void }) {
  const { t } = useLocale()
  const { run, pending } = useAction()
  const kinds = useKindOptions()
  const [id] = useState(newId)
  const [kind, setKind] = useState<Kind>(category?.kind ?? 'expense')
  const [name, setName] = useState(category?.name ?? '')
  const [look, setLook] = useState<Look>(category ?? { icon: 'gift', color: '#D22F74' })
  const limit = useAmount(category?.limit)
  const [before] = useState(() => JSON.stringify([name, look.icon, look.color, limit.text]))
  const save = async () => {
    if (!name.trim()) return showToast({ kind: 'error', text: t('err.nameRequired') })
    if (limit.text && limit.value === null) return showToast({ kind: 'error', text: t(limit.problem) })
    const body = { name: name.trim(), icon: look.icon, color: look.color, ...(kind === 'expense' ? { limit: limit.value ? limit.amount : null } : {}) }
    const saved = await run(() => (category ? api.patch(`/categories/${category.id}`, body) : api.post('/categories', { id, kind, ...body })), { done: t('category.saved') })
    if (saved) onClose()
  }
  return (
    <Modal
      title={t(category ? 'category.edit' : 'category.add')}
      width={460}
      onClose={onClose}
      onSubmit={save}
      dirty={before !== JSON.stringify([name, look.icon, look.color, limit.text])}
      footer={<><Button kind="soft" size="large" onClick={onClose}>{t('common.cancel')}</Button><Button type="submit" size="large" disabled={pending}>{t('common.save')}</Button></>}
    >
      {!category && <Segmented label={t('tx.kind')} options={kinds} value={kind} onChange={setKind} />}
      <NameField look={look} label={t('common.name')} value={name} onChange={setName} placeholder={t('category.namePlaceholder')} />
      {kind === 'expense' && <AmountField label={t('category.limit')} state={limit} placeholder={t('category.noLimit')} />}
      <LookFields form="category" value={look} onChange={setLook} />
    </Modal>
  )
}
