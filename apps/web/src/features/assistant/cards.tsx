import { ArrowRight, Bookmark, Check, ChevronRight, Download, Undo2, X } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useNavigate } from 'react-router'
import { api, query } from '../../api/client.ts'
import type { ChatCard, DebtPerson, Transaction } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { kindClass, personColor, signClass } from '../../lib/color.ts'
import { addDays, daysBetween, monthOf, monthRange } from '../../lib/dates.ts'
import { downloadExport } from '../../lib/download.ts'
import { isTextKey, number, useLocale, type Locale, type TextKey } from '../../lib/locale.ts'
import { describeSchedule } from '../../lib/schedule.ts'
import { CategoryBars, ForecastChart } from '../../ui/charts.tsx'
import { Button, Progress, Ring } from '../../ui/controls.tsx'
import { Initial, Tile } from '../../ui/Glyph.tsx'
import { Row } from '../../ui/layout.tsx'
import { showToast } from '../../ui/toast.ts'
import { describeTransaction } from '../transactions/TransactionRows.tsx'
import type { Adjusted, LimitPlanPayload, Named, Payloads, PurchasePayload, TransactionsSaved, Transferred } from './payloads.ts'
import { ReceiptCard } from './ReceiptCard.tsx'

const shortList = 5

/** Everything a card can do besides showing data. */
export interface CardActions {
  /** Sends a new question, for cards with choices. */
  onAsk: (question: string) => void
  busy: boolean
  /** In-memory receipt photo data URL attached to this turn, if still available. */
  photo?: string
}

type Parts = { body: ReactNode; saved?: TextKey; note?: string; link?: { label: string; to: string } }

/** Draws one card of an answer: its content, its state and its buttons. */
export function CardView({ card, ...actions }: { card: ChatCard } & CardActions) {
  const locale = useLocale()
  if (card.type === 'receipt') return <ReceiptCard card={card} photo={actions.photo} />
  const parts = describe(card, locale, actions)
  if (!parts) return null
  if (card.type === 'choices' || card.type === 'screen' || card.type === 'export') return parts.body
  return (
    <div className="w-full max-w-110 rounded-3xl border border-line px-4 pt-3.5 pb-3">
      {parts.body}
      {card.type === 'confirm' || card.type === 'limit_plan' ? <Decision card={card} /> : <Footer card={card} saved={parts.saved} note={parts.note} link={parts.link} />}
    </div>
  )
}

function Footer({ card, saved, note, link }: { card: ChatCard; saved?: TextKey; note?: string; link?: Parts['link'] }) {
  const { t } = useLocale()
  const navigate = useNavigate()
  const { run, pending } = useAction()
  const [undone, setUndone] = useState(false)
  if (!saved && !link) return null
  const reverted = undone || card.status === 'undone'
  const undo = async () => {
    if (await run(() => api.post(`/undo/${card.undo_id}`))) setUndone(true)
  }
  const Icon = reverted ? Undo2 : Check
  return (
    <div className="mt-2 flex min-h-11 items-center justify-between gap-3 border-t border-line pt-1 text-sm font-medium">
      {saved ? <span className={`flex items-center gap-2 ${reverted ? 'text-muted' : 'text-brand'}`}><Icon aria-hidden="true" size={17} strokeWidth={2.4} />{t(reverted ? 'ai.undone' : saved)}</span> : <span className="font-normal text-muted">{note}</span>}
      {saved && card.undo_id && !reverted && <button type="button" disabled={pending} onClick={undo} className="min-h-11 px-1 font-semibold text-brand">{t('common.undo')}</button>}
      {link && <button type="button" onClick={() => navigate(link.to)} className="min-h-11 px-1 font-semibold text-brand">{link.label}</button>}
    </div>
  )
}

/** Buttons of an action that waits for the user, or what became of it. */
function Decision({ card }: { card: ChatCard }) {
  const { t } = useLocale()
  const { run, pending } = useAction()
  const [outcome, setOutcome] = useState<ChatCard['status']>()
  const [undoId, setUndoId] = useState<string | undefined>(card.undo_id ?? undefined)
  const isLimitPlan = card.type === 'limit_plan'
  const confirmPayload = isLimitPlan ? null : (card.payload as Payloads['confirm'])
  const removes = Boolean(confirmPayload?.operation.endsWith('delete'))
  const status = outcome ?? card.status
  const doneKey: TextKey = isLimitPlan ? 'advice.applied' : removes ? 'ai.deleted' : 'ai.confirmed'

  const undo = async () => {
    if (!undoId) return
    if (await run(() => api.post(`/undo/${undoId}`))) {
      setOutcome('undone')
      setUndoId(undefined)
    }
  }

  const decide = async (choice: 'confirm' | 'cancel') => {
    const result = await run(() => api.post<{ status: ChatCard['status']; undo_id?: string }>(`/ai/actions/${card.action_id}/${choice}`))
    if (!result) return
    setOutcome(result.status)
    const nextUndoId = result.undo_id
    if (nextUndoId) {
      setUndoId(nextUndoId)
      showToast({ kind: 'ok', text: t(doneKey), action: { label: t('common.undo'), run: () => void run(() => api.post(`/undo/${nextUndoId}`)).then((ok) => { if (ok) { setOutcome('undone'); setUndoId(undefined) } }) } })
    }
  }
  if (status !== 'pending') {
    const text: TextKey = status === 'done' ? doneKey : status === 'undone' ? 'ai.undone' : status === 'cancelled' ? 'ai.kept' : 'ai.expired'
    const Icon = status === 'done' ? Check : status === 'undone' ? Undo2 : X
    return (
      <div className="mt-2 flex min-h-11 items-center justify-between gap-3 border-t border-line pt-1 text-sm font-medium">
        <span className={`flex items-center gap-2 ${status === 'done' && isLimitPlan ? 'text-brand' : 'text-muted'}`}>
          <Icon aria-hidden="true" size={17} strokeWidth={2.4} />{t(text)}
        </span>
        {status === 'done' && isLimitPlan && undoId && (
          <button type="button" disabled={pending} onClick={undo} className="min-h-11 px-1 font-semibold text-brand">{t('common.undo')}</button>
        )}
      </div>
    )
  }
  const preview = confirmPayload?.preview
  const count = preview && 'count' in preview ? preview.count : 1
  return (
    <div className="mt-3 mb-1 flex gap-2.5">
      <Button kind="soft" size="large" className="flex-1" disabled={pending} onClick={() => decide('cancel')}>{t(removes ? 'common.keep' : 'ai.skip')}</Button>
      <Button kind={removes ? 'danger' : 'primary'} size="large" className={isLimitPlan ? 'flex-[1.6]' : 'flex-1'} disabled={pending} onClick={() => decide('confirm')}>
        {isLimitPlan ? t('advice.apply') : removes ? t('common.delete') : confirmPayload?.operation === 'transaction_update' && count > 1 ? t('ai.updateAll', { count }) : t('ai.agree')}
      </Button>
    </div>
  )
}

function Big({ label, value, aside, className = '' }: { label: ReactNode; value: ReactNode; aside?: ReactNode; className?: string }) {
  return (
    <div className="mb-2 flex items-end justify-between gap-4">
      <div><div className="text-sm text-muted">{label}</div><div className={`text-2xl leading-tight font-semibold tracking-tight ${className}`}>{value}</div></div>
      {aside && <div className="pb-0.5 text-right text-sm text-muted">{aside}</div>}
    </div>
  )
}

function Line({ label, value, className = '' }: { label: ReactNode; value: ReactNode; className?: string }) {
  return <div className="flex min-h-10 items-center justify-between gap-4 border-t border-line text-sm first:border-t-0"><span className="text-muted">{label}</span><span className={`text-right font-semibold ${className}`}>{value}</span></div>
}

function Badge({ children, warn }: { children: ReactNode; warn?: boolean }) {
  return <span className={`inline-block rounded-xl px-2.5 py-1 text-xs font-semibold ${warn ? 'bg-danger-soft text-warn' : 'bg-soft text-brand'}`}>{children}</span>
}

function transactionRow(item: Transaction, locale: Locale) {
  const { icon, color, title, amount, amountClass } = describeTransaction(item, locale)
  const wallet = item.to_wallet_name ? `${item.wallet_name} → ${item.to_wallet_name}` : item.wallet_name
  return <Row key={item.id} icon={<Tile icon={icon} color={color} size={38} />} title={title} detail={`${locale.relative(item.occurred_on)}, ${wallet}`} amount={amount} amountClass={amountClass} />
}

function transactionRows({ items, count, total }: { items: Transaction[]; count: number; total: string }, locale: Locale) {
  return (
    <>
      {items.slice(0, shortList).map((item) => transactionRow(item, locale))}
      {count > shortList && <p className="pt-1 text-sm font-medium text-muted">{locale.t('ai.txTotal', { count, amount: locale.money(total) })}</p>}
    </>
  )
}

function transferBody({ from, to, amount }: Transferred, { money }: Locale) {
  const side = (wallet: Transferred['from']) => (
    <div className="flex min-w-0 flex-1 flex-col items-center text-center text-sm">
      <Tile icon={wallet.icon} color={wallet.color} size={42} />
      <span className="mt-1.5 max-w-full truncate font-medium">{wallet.name}</span>
      <span className="text-muted">{money(wallet.balance)}</span>
    </div>
  )
  return (
    <>
      <div className="flex items-center gap-2">
        {side(from)}
        <div className="flex flex-col items-center text-brand"><span className="font-semibold text-ink">{money(amount)}</span><ArrowRight aria-hidden="true" size={26} /></div>
        {side(to)}
      </div>
    </>
  )
}

function adjustBody({ wallet, before, after, delta }: Adjusted, { t, money, signed }: Locale) {
  return (
    <>
      <Row icon={<Tile icon={wallet.icon} color={wallet.color} size={38} />} title={wallet.name} detail={t('adjust.title')} amount={signed(delta)} amountClass={signClass(delta)} />
      <Line label={t('adjust.inApp')} value={money(before)} />
      <Line label={t('adjust.actual')} value={money(after)} />
    </>
  )
}

function namedBody({ operation, name, icon, color, amount, detail }: Named, { t, money, isKey }: Locale & { isKey: (key: string) => key is TextKey }) {
  const key = `op.${operation}`
  return (
    <Row
      icon={operation.startsWith('debt_person') ? <Initial name={name} color={personColor(name)} size={38} /> : <Tile icon={icon ?? 'tag'} color={color} size={38} />}
      title={name}
      detail={detail || (isKey(key) ? t(key) : undefined)}
      amount={amount === undefined || amount === null ? undefined : money(amount)}
    />
  )
}

function personBody(person: DebtPerson, { t, money }: Locale) {
  const balance = Number(person.balance)
  return (
    <Row
      key={person.id}
      icon={<Initial name={person.name} color={personColor(person.name)} size={38} />}
      title={person.name}
      detail={t(balance > 0 ? 'debt.owesMe' : balance < 0 ? 'debt.iOwe' : 'debt.settled')}
      amount={money(Math.abs(balance))}
      amountClass={signClass(balance)}
    />
  )
}

/** Names a period: a month when it is one, otherwise its days. */
function periodName(from: string, to: string, { month, date }: Locale): string {
  return monthRange(monthOf(from)).from === from && monthOf(from) === monthOf(to) ? month(monthOf(from)) : `${date(from)} – ${date(to)}`
}

/** Horizontal bars for grouped totals; time groups keep their calendar order. */
function GroupBars({ groups, name }: { groups: { key: string; total: string }[]; name: (key: string) => string }) {
  const { brief, money } = useLocale()
  const largest = Math.max(1, ...groups.map((group) => Number(group.total)))
  return groups.slice(0, 12).map((group) => (
    <div key={group.key} title={money(group.total)} className="grid min-h-8 grid-cols-[84px_1fr_64px] items-center gap-3 text-sm">
      <span className="truncate">{name(group.key)}</span>
      <Progress percent={(Number(group.total) / largest) * 100} height={10} track="bg-transparent" color={Number(group.total) === largest ? 'bg-brand' : 'bg-[#8fbab5]'} />
      <span className="text-right font-medium">{brief(group.total)}</span>
    </div>
  ))
}

/** Changes per category around a middle line: more to the right, less to the left. */
function ChangeBars({ items }: { items: Payloads['comparison']['by_category'] }) {
  const { brief, money } = useLocale()
  const largest = Math.max(1, ...items.map((item) => Math.abs(Number(item.change))))
  return items.slice(0, shortList).map((item) => {
    const change = Number(item.change)
    const width = `${(Math.abs(change) / largest) * 50}%`
    return (
      <div key={item.name} title={`${money(item.previous)} → ${money(item.current)}`} className="grid min-h-8 grid-cols-[84px_1fr_64px] items-center gap-3 text-sm">
        <span className="truncate">{item.name}</span>
        <span className="relative h-full min-h-8 before:absolute before:inset-y-0 before:left-1/2 before:w-px before:bg-track">
          <span className={`absolute top-1/2 h-2.5 -translate-y-1/2 rounded-[4px] ${change > 0 ? 'left-1/2 bg-over' : 'right-1/2 bg-brand'}`} style={{ width }} />
        </span>
        <span className="text-right font-medium">{change > 0 ? '+' : change < 0 ? '−' : ''}{brief(Math.abs(change))}</span>
      </div>
    )
  })
}

const screens: Record<string, [string, TextKey]> = {
  overview: ['/', 'nav.overview'], transactions: ['/transactions', 'nav.transactions'], stats: ['/stats', 'nav.stats'], wallets: ['/wallets', 'nav.wallets'],
  categories: ['/categories', 'nav.categories'], debts: ['/debts', 'nav.debts'], goals: ['/goals', 'nav.goals'], recurring: ['/recurring', 'nav.recurring'],
  quick_entries: ['/categories#quick', 'settings.quick'], settings: ['/settings', 'nav.settings'], export: ['/settings', 'settings.export'],
  memories: ['/settings#memories', 'memory.title'],
}
const withDetail = ['wallets', 'categories', 'debts', 'goals']

function ScreenLink({ screen, id, month }: Payloads['screen']) {
  const { t } = useLocale()
  const navigate = useNavigate()
  const [path, label] = screens[screen] ?? ['/', 'nav.overview']
  const monthly = month && (screen === 'transactions' || screen === 'categories') ? `?month=${month}` : ''
  return <Button kind="soft" onClick={() => navigate(`${path}${id && withDetail.includes(screen) ? `/${id}` : ''}${monthly}`)}>{t('ai.openScreen', { name: t(label as TextKey) })}<ChevronRight aria-hidden="true" size={17} /></Button>
}

function ExportLink({ format, from, to }: Payloads['export']) {
  const { t } = useLocale()
  const download = async () => {
    try {
      await downloadExport(format, from ?? undefined, to ?? undefined)
    } catch {
      showToast({ kind: 'error', text: t('settings.exportFailed') })
    }
  }
  return <Button kind="soft" icon={Download} onClick={download}>{t('ai.download', { format: format === 'xlsx' ? 'Excel' : format.toUpperCase() })}</Button>
}

/** Turns a card into its content. Unknown types show nothing; the answer text still does. */
function describe(card: ChatCard, locale: Locale, { onAsk, busy }: CardActions): Parts | null {
  const { t, money, signed, flow, brief, date, month, relative } = locale
  const is = <K extends keyof Payloads>(type: K, _payload: unknown): _payload is Payloads[K] => card.type === type
  const p = card.payload
  const go = (label: TextKey, to: string) => ({ label: t('ai.openScreen', { name: t(label) }), to })
  const all = (to: string) => ({ label: t('common.view'), to })

  if (is('overview', p)) {
    const net = Number(p.income) - Number(p.expense)
    return {
      body: (
        <>
          <Big label={t('category.spentIn', { month: locale.monthInline(p.month) })} value={flow('expense', p.expense)} className={kindClass('expense')} />
          <Line label={t('common.income')} value={flow('income', p.income)} className={kindClass('income')} />
          <Line label={t('common.cashFlow')} value={money(net)} className={net < 0 ? signClass(net) : ''} />
        </>
      ),
      link: go('nav.overview', '/'),
    }
  }
  if (is('transactions', p)) {
    const { filter, items, summary } = p
    const kind = Number(summary.expense) > 0 || filter.kind === 'expense' ? 'expense' : 'income'
    // Transfers alone add up to nothing.
    const total = Number(summary[kind]) > 0 ? flow(kind, summary[kind]) : ''
    const to = `/transactions${query({
      from: filter.from, to: filter.to, kind: filter.kind, wallet_id: filter.wallet_ids?.[0], category_id: filter.uncategorized ? 'none' : filter.category_ids?.[0],
      q: filter.text, min_amount: filter.min_amount ?? undefined, max_amount: filter.max_amount ?? undefined,
    })}`
    return {
      body: <><Big label={t('tx.count', { count: summary.count })} value={total} className={kindClass(kind)} />{items.slice(0, shortList).map((item) => transactionRow(item, locale))}{items.length === 0 && <p className="py-2 text-sm text-muted">{t('tx.noneFound')}</p>}</>,
      link: items.length > 0 ? all(to) : undefined,
    }
  }
  if (is('wallets', p)) {
    return {
      body: (
        <>
          <Big label={t('wallet.total')} value={money(p.total_assets)} />
          <div className="grid grid-cols-2 gap-2">
            {p.items.map((wallet) => <div key={wallet.id} className="min-w-0 rounded-[20px] bg-card p-3"><Tile icon={wallet.icon} color={wallet.color} size={32} /><div className="mt-2 truncate text-sm text-muted">{wallet.name}</div><div className="font-semibold">{money(wallet.balance)}</div></div>)}
          </div>
        </>
      ),
      link: go('nav.wallets', '/wallets'),
    }
  }
  if (is('wallet', p)) {
    return {
      body: <><Row icon={<Tile icon={p.icon} color={p.color} size={38} />} title={p.name} amount={money(p.balance)} /><Line label={t('wallet.inflow', { month: locale.monthInline(p.month) })} value={flow('income', p.inflow)} className="text-income" /><Line label={t('wallet.outflow', { month: locale.monthInline(p.month) })} value={flow('expense', p.outflow)} className="text-expense" /></>,
      link: all(`/wallets/${p.id}`),
    }
  }
  if (is('categories', p)) {
    const items = p.items.filter((item) => Number(item.total) > 0 || item.limit !== null || p.items.length === 1).slice(0, 8)
    return { body: <CategoryBars items={items.map((item) => ({ ...item, category_id: item.id, share: 0 }))} />, link: go('nav.categories', '/categories') }
  }
  if (is('limits', p)) {
    // The question is where money is tight, so categories far from their limit only fill in when nothing is close.
    const close = p.items.filter((item) => item.state !== 'ok')
    const items = (close.length > 0 ? close : p.items).slice(0, shortList)
    return {
      body: items.length === 0 ? <p className="pb-1">{t('category.noLimit')}</p> : <CategoryBars items={items.map(({ spent, ...item }) => ({ ...item, total: spent, count: 0, share: 0, left: null }))} />,
      note: items.length > 0 ? t('ai.limitCount', { count: items.length, all: p.items.length }) : undefined,
      link: all('/categories'),
    }
  }
  if (is('debts', p)) {
    return { body: <><div className="mb-1 grid grid-cols-2 gap-3"><Big label={t('debt.owesMe')} value={brief(p.owed_to_me)} className={signClass(p.owed_to_me)} /><Big label={t('debt.iOwe')} value={brief(p.owed_by_me)} className={signClass(-Number(p.owed_by_me))} /></div>{p.items.filter((person) => Number(person.balance) !== 0).slice(0, 6).map((person) => personBody(person, locale))}</>, link: go('nav.debts', '/debts') }
  }
  if (is('debt_person', p)) {
    return { body: <>{personBody(p, locale)}{p.entries.slice(0, shortList).map((entry) => <Line key={entry.id} label={`${relative(entry.occurred_on)}, ${entry.note || t(entry.direction === 'gave' ? 'debt.gave' : 'debt.received')}`} value={signed(entry.direction === 'gave' ? entry.amount : -Number(entry.amount))} className={signClass(entry.direction === 'gave' ? 1 : -1)} />)}</>, link: all(`/debts/${p.id}`) }
  }
  if (is('goals', p)) {
    return {
      body: p.items.map((goal) => (
        <div key={goal.id} className="flex min-h-18 items-center gap-3.5">
          <Ring percent={(Number(goal.saved) / Math.max(1, Number(goal.target_amount))) * 100} size={58} />
          <div className="min-w-0"><div className="truncate font-medium">{goal.name}</div><div className="text-sm text-muted">{Number(goal.missing) > 0 ? `${t('goal.missing')} ${money(goal.missing)}` : t('goal.full')}</div></div>
        </div>
      )),
      link: go('nav.goals', '/goals'),
    }
  }
  if (is('recurring', p)) {
    return { body: <><Big label={t('recurring.upcoming', { days: p.days })} value={money(p.upcoming_expense)} />{p.items.filter((rule) => rule.is_active).slice(0, 6).map((rule) => <Row key={rule.id} icon={<Tile icon={rule.category_icon} color={rule.category_color} size={38} />} title={rule.name} detail={t('recurring.nextOn', { date: date(rule.next_run_on) })} amount={flow(rule.kind, rule.amount)} amountClass={kindClass(rule.kind)} />)}</>, link: go('nav.recurring', '/recurring') }
  }
  if (is('quick_entries', p)) {
    return { body: p.items.map((entry) => <Row key={entry.id} icon={<Tile icon={entry.category_icon} color={entry.category_color} size={38} />} title={entry.name} detail={entry.wallet_name} amount={money(entry.amount)} />), link: go('settings.quick', '/categories#quick') }
  }
  if (is('transactions_saved', p)) return { body: transactionRows(p, locale), saved: p.operation.endsWith('delete') ? 'ai.deleted' : p.operation.endsWith('update') ? 'ai.edited' : 'ai.saved' }
  if (is('transaction_updated', p)) {
    const { before, after } = p
    const changes: [TextKey, string, string][] = [
      ['common.amount', money(before.amount), money(after.amount)], ['common.category', before.category_name ?? t('common.uncategorized'), after.category_name ?? t('common.uncategorized')],
      ['common.wallet', before.wallet_name, after.wallet_name], ['common.date', relative(before.occurred_on), relative(after.occurred_on)], ['common.content', before.note, after.note],
    ]
    return { body: <>{transactionRow(after, locale)}{changes.filter(([, old, now]) => old !== now).map(([label, old, now]) => <Line key={label} label={t(label)} value={<><s className="font-normal text-muted">{old || t('common.none')}</s> {now || t('common.none')}</>} />)}</>, saved: 'ai.edited' }
  }
  if (is('wallet_saved', p)) return { body: <Row icon={<Tile icon={p.icon} color={p.color} size={38} />} title={p.name} amount={money(p.balance)} />, saved: 'ai.saved' }
  if (is('adjusted', p)) return { body: adjustBody(p, locale), saved: 'ai.saved' }
  if (is('transfer_saved', p)) return { body: transferBody(p, locale), saved: 'ai.moved' }
  if (is('category_saved', p)) return { body: p.limit === null ? <Row icon={<Tile icon={p.icon} color={p.color} size={38} />} title={p.name} /> : <CategoryBars items={[{ ...p, category_id: p.id, share: 0 }]} />, saved: 'ai.saved' }
  if (is('changed', p)) return { body: namedBody(p, { ...locale, isKey: isTextKey }), saved: p.operation.endsWith('delete') ? 'ai.deleted' : 'ai.saved' }
  if (is('debt_saved', p)) return { body: <>{personBody(p.person, locale)}<Line label={t(p.entry.direction === 'gave' ? 'debt.gave' : 'debt.received')} value={money(p.entry.amount)} />{p.entry.wallet_name && <Line label={t('common.wallet')} value={p.entry.wallet_name} />}</>, saved: 'ai.saved' }
  if (is('goal_saved', p)) {
    const target = Math.max(1, Number(p.goal.target_amount))
    return {
      body: (
        <div className="flex items-center gap-4">
          <Ring percent={(Number(p.goal.saved) / target) * 100} previous={p.direction === 'deposit' ? (Number(p.previous_saved) / target) * 100 : undefined} size={76} />
          <div className="min-w-0"><div className="truncate font-medium">{p.goal.name}</div>{p.direction && <div className={`font-semibold ${signClass(p.direction === 'deposit' ? 1 : -1)}`}>{signed(p.direction === 'deposit' ? p.amount : -Number(p.amount))}</div>}<div className="text-sm text-muted">{Number(p.goal.missing) > 0 ? `${t('goal.missing')} ${money(p.goal.missing)}` : t('goal.full')}</div></div>
        </div>
      ),
      saved: 'ai.saved',
    }
  }
  if (is('recurring_saved', p)) return { body: <><Row icon={<Tile icon={p.category_icon} color={p.category_color} size={38} />} title={p.name} detail={describeSchedule(p, locale)} amount={flow(p.kind, p.amount)} amountClass={kindClass(p.kind)} />{p.is_active ? <Line label={t('recurring.next')} value={relative(p.next_run_on)} /> : <Line label={t('recurring.repeat')} value={t('recurring.off')} />}</>, saved: 'ai.saved' }
  if (is('memory_saved', p) || is('memory_deleted', p)) {
    return {
      body: (
        <Row
          icon={<span aria-hidden="true" className="flex size-9.5 shrink-0 items-center justify-center rounded-[13px] bg-soft text-brand"><Bookmark size={20} /></span>}
          title={p.content}
          long
        />
      ),
      saved: card.type === 'memory_deleted' ? 'memory.deleted' : 'memory.saved',
    }
  }
  if (card.type === 'undone') return { body: <p className="flex items-center gap-2 pb-1 font-medium"><Undo2 aria-hidden="true" size={18} className="text-brand" />{t('ai.undone')}</p> }
  if (is('stats', p)) {
    const { group_by: by, result } = p
    const label = by && isTextKey(`ai.group.${by}`) ? t(`ai.group.${by}` as TextKey) : t('ai.stats')
    const name = (key: string) => (by === 'month' ? month(key) : by === 'day' ? date(key) : by === 'week' ? `${date(key)} – ${date(addDays(key, 6))}` : by === 'weekday' ? locale.weekdayName(Number(key[0])) : key)
    return {
      body: (
        <>
          <Big label={`${t(result.kind === 'income' ? 'common.income' : 'common.expense')}, ${t('tx.count', { count: result.summary.count })}`} value={flow(result.kind, result.summary.total)} className={kindClass(result.kind)} aside={periodName(result.from, result.to, locale)} />
          {result.groups && result.groups.length > 0 ? <><p className="mt-2 mb-1 text-sm font-semibold">{label}</p><GroupBars groups={result.groups} name={name} /></> : <Line label={t('ai.average')} value={money(result.summary.average)} />}
        </>
      ),
    }
  }
  if (is('comparison', p)) {
    const days = daysBetween(p.from, p.to) + 1
    const [before, now] = [periodName(p.previous_from, p.previous_to, locale), periodName(p.from, p.to, locale)]
    return {
      body: (
        <>
          <div className="mb-3 flex justify-between gap-3"><span className="font-semibold">{t('ai.compareWith', { period: before })}</span><span className="text-sm whitespace-nowrap text-muted">{t('ai.sameDays', { days })}</span></div>
          <div className="mb-2 grid grid-cols-2 gap-2">
            <div className="rounded-2xl bg-card px-3 py-2"><div className="text-sm text-muted">{before}</div><div className="font-semibold">{money(p.previous.total)}</div></div>
            <div className="rounded-2xl bg-soft px-3 py-2"><div className="text-sm text-brand">{now}</div><div className="font-semibold">{money(p.current.total)}</div></div>
          </div>
          <ChangeBars items={p.by_category} />
        </>
      ),
    }
  }
  if (is('month_forecast', p)) {
    const previous = month(p.previous_month).replace(/,? \d{4}$/, '')
    return {
      body: (
        <>
          <div className="flex justify-between gap-4 *:last:text-right">
            <Big label={t('ai.forecastEnd')} value={brief(p.forecast)} />
            <Big label={previous} value={brief(p.previous_spent)} />
          </div>
          <ForecastChart daily={p.daily.map(Number)} days={p.days_elapsed + p.days_left} forecast={Number(p.forecast)} previous={Number(p.previous_spent)} previousName={previous} />
          {p.low_confidence && <p className="mt-1 text-sm text-muted">{t('ai.lowConfidence')}</p>}
        </>
      ),
    }
  }
  if (is('balance_forecast', p)) {
    return { body: <><Big label={t('ai.balanceOn', { date: date(p.until) })} value={money(p.forecast)} /><Line label={t('common.today')} value={money(p.balance)} /><Line label={t('ai.lowest', { date: date(p.lowest_on) })} value={money(p.lowest_balance)} className={Number(p.lowest_balance) < 0 ? signClass(-1) : ''} />{p.low_confidence && <p className="mt-1 text-sm text-muted">{t('ai.lowConfidence')}</p>}</> }
  }
  if (is('anomalies', p)) {
    const large = p.unusually_large ?? []
    const twice = p.possible_duplicates ?? []
    const surges = p.category_surges ?? []
    return {
      body: (
        <div className="flex flex-col gap-2">
          {twice.slice(0, 3).map((group) => group[0] && <div key={group[0].transaction_id}><Badge warn>{t('ai.duplicate')}</Badge><Row icon={<Tile icon="tag" size={38} />} title={group[0].note || group[0].category} detail={`${relative(group[0].occurred_on)}, ${t('ai.timesText', { count: group.length })}`} amount={money(group[0].amount)} /></div>)}
          {large.slice(0, 3).map((item) => <div key={item.transaction_id}><Badge warn>{t('ai.large')}</Badge><Row icon={<Tile icon="tag" size={38} />} title={item.note || item.category} detail={`${relative(item.occurred_on)}, ${t('ai.largeText', { amount: money(item.typical ?? 0) })}`} amount={money(item.amount)} /></div>)}
          {surges.slice(0, 3).map((item) => <div key={item.category}><Badge warn>{t('ai.surge')}</Badge><Row icon={<Tile icon="tag" size={38} />} title={item.category} detail={t('ai.surgeText', { amount: money(item.average) })} amount={money(item.current)} /></div>)}
          {large.length + twice.length + surges.length === 0 && <p className="pb-1">{t('ai.nothingOdd')}</p>}
        </div>
      ),
    }
  }
  if (is('repetitions', p)) {
    const items = Array.isArray(p) ? p : (p.items ?? [])
    return {
      body: items.length === 0 ? <p className="pb-1">{t('ai.noRepeats')}</p> : items.slice(0, 4).map((item) => (
        <div key={`${item.name}${item.amount}`} className="mb-2">
          <Badge>{describeSchedule({ frequency: item.frequency, every: 1, weekdays: null, month_day: Number(item.last_on.slice(8)) }, locale)}</Badge>
          <Row icon={<Tile icon="tag" size={38} />} title={item.name} detail={t('ai.repeatsText', { count: item.count, date: date(item.last_on) })} amount={money(item.amount)} />
          <Button kind="soft" className="w-full" disabled={busy} onClick={() => onAsk(`${t('ai.setRecurring')}: ${item.name} ${money(item.amount)}`)}>{t('ai.setRecurring')}</Button>
        </div>
      )),
    }
  }
  if (is('goal_plan', p)) {
    return {
      body: p.items.map((plan) => (
        <div key={plan.id} className="mb-1">
          <div className="flex items-center gap-3.5 pb-2"><Ring percent={(Number(plan.saved) / Math.max(1, Number(plan.target_amount))) * 100} size={58} /><div className="min-w-0"><div className="truncate font-medium">{plan.name}</div><div className="text-sm text-muted">{t('goal.missing')} {money(plan.missing)}</div></div></div>
          {plan.monthly_needed !== null && <Line label={t('ai.needMonthly')} value={money(plan.monthly_needed)} />}
          <Line label={t('ai.actualMonthly')} value={money(plan.average_monthly_deposit)} />
          <Line label={t('ai.projected')} value={plan.projected_month ? month(plan.projected_month) : t('ai.never')} className={plan.late ? 'text-warn' : ''} />
        </div>
      )),
      link: go('nav.goals', '/goals'),
    }
  }
  if (is('scenario', p)) {
    const { before, after, cash_flow_month: flowMonth } = p.result
    const plus = (value: string) => `${Number(value) > 0 ? '+' : ''}${brief(value)}`
    const rows = [
      [t('ai.cashFlowIn', { month: locale.monthInline(flowMonth) }), plus(before.cash_flow), plus(after.cash_flow), signClass(after.cash_flow)],
      [t('wallet.total'), brief(before.balance.forecast), brief(after.balance.forecast), Number(after.balance.forecast) < 0 ? signClass(-1) : ''],
    ]
    return {
      body: (
        <>
          {p.changes.filter((change) => change.type === 'purchase').map((change) => (
            <Row key={`${change.name}${change.on}`} icon={<Tile icon="bag" color="#D22F74" size={38} />} title={change.name || t(change.kind === 'income' ? 'common.income' : 'common.expense')} detail={change.on ? date(change.on) : undefined} amount={money(change.amount)} />
          ))}
          {rows.map(([label, old, now, color]) => <Line key={label} label={label} value={<span className="flex items-center gap-2"><span className="font-normal text-muted">{old}</span><ChevronRight aria-hidden="true" size={14} className="text-muted" /><span className={color}>{now}</span></span>} />)}
          <p className="border-t border-line pt-2 text-sm text-muted">{t('ai.simulated')}</p>
        </>
      ),
    }
  }
  if (is('purchase', p)) return { body: <PurchaseBody payload={p} /> }
  if (is('limit_plan', p)) return { body: <LimitPlanBody payload={p} /> }
  if (is('calculation', p)) return { body: <Big label={p.expression} value={number(Number(p.result))} /> }
  if (is('screen', p)) return { body: <ScreenLink {...p} /> }
  if (is('export', p)) return { body: <ExportLink {...p} /> }
  if (is('choices', p)) {
    return {
      body: (
        <div className="flex flex-wrap gap-2">
          {p.options.map((option) => (
            <button key={option.label} type="button" disabled={busy} onClick={() => onAsk(option.label)} className="min-h-12 rounded-[18px] bg-soft px-4 py-2 text-left text-brand hover:bg-track disabled:opacity-50">
              <span className="block font-semibold">{option.label}</span>
              {option.detail && <span className="block text-sm text-muted">{option.detail}</span>}
            </button>
          ))}
        </div>
      ),
    }
  }
  if (is('confirm', p)) {
    const title = `op.${p.operation}`
    const { preview } = p
    const body = 'items' in preview ? <>{transactionRows(preview, locale)}<Settings values={preview} /></> : 'delta' in preview ? adjustBody(preview, locale) : namedBody({ ...preview, operation: p.operation }, { ...locale, isKey: isTextKey })
    return { body: <><p className="mb-1 text-sm font-semibold">{isTextKey(title) ? t(title) : t('ai.agree')}</p>{body}</> }
  }
  return null
}

/** The new values of a bulk change that waits for approval. */
function Settings({ values: { set } }: { values: TransactionsSaved }) {
  const { t, money, relative } = useLocale()
  if (!set) return null
  const rows: [TextKey, string | undefined][] = [['common.wallet', set.wallet], ['common.category', set.category], ['common.date', set.occurred_on && relative(set.occurred_on)], ['common.amount', set.amount && money(set.amount)]]
  return rows.map(([label, value]) => value && <Line key={label} label={t(label)} value={value} />)
}

/** Formats YYYY-MM-DD as day/month without the year, e.g. 5/4. */
function shortDay(day: string): string {
  const [, m, d] = day.split('-')
  return `${Number(d)}/${Number(m)}`
}

/** Renders the purchase affordability card with one or two comparison columns. */
function PurchaseBody({ payload }: { payload: PurchasePayload }) {
  const { t, money, brief, today } = useLocale()
  const navigate = useNavigate()
  const { day, wait } = payload
  const isNo = day.verdict === 'goals' || day.verdict === 'short'
  const isTight = day.verdict === 'tight'
  const twoCols = day.verdict !== 'ok' && wait !== null
  const hasGoals = Number(day.reserved_for_goals) > 0 || (wait !== null && Number(wait.reserved_for_goals) > 0) || day.delays.length > 0

  const badgeClass = isNo ? 'bg-loss-soft text-loss-ink' : isTight ? 'bg-[#FFF3CF] text-[#6E4D00]' : 'bg-gain-soft text-gain-ink'
  const badgeLabel: TextKey = isNo ? 'advice.no' : isTight ? 'advice.tight' : 'advice.ok'
  const dayColLabel = day.on === today ? t('advice.today') : t('advice.onDay', { date: shortDay(day.on) })

  const basis = payload.income
    ? payload.income.day !== null
      ? t('advice.basis', { income: brief(payload.income.amount), day: payload.income.day, keep: brief(payload.keep) })
      : t('advice.basisIncome', { income: brief(payload.income.amount), keep: brief(payload.keep) })
    : t('advice.basisKeep', { keep: brief(payload.keep) })

  const rowGrid = twoCols ? 'grid-cols-[minmax(0,1fr)_auto_auto]' : 'grid-cols-[minmax(0,1fr)_auto]'

  const dataRow = (key: string, label: string, left: string, leftClass: string, right?: string, border = true) => (
    <div key={key} className={`grid ${rowGrid} items-center gap-x-3 py-2.5 text-sm ${border ? 'border-t border-line' : ''}`}>
      <span className="min-w-0 break-words text-ink">{label}</span>
      <span className={`text-right font-semibold whitespace-nowrap ${leftClass}`}>{left}</span>
      {twoCols && <span className="text-right font-semibold whitespace-nowrap text-ink">{right ?? ''}</span>}
    </div>
  )

  return (
    <div>
      <div className="flex items-center gap-3 pb-3">
        <Tile icon="bag" color="#D22F74" size={40} />
        <div className="min-w-0 flex-1">
          <div className="truncate font-medium">{payload.name}</div>
          <div className="mt-0.5 font-semibold">{money(payload.amount)}</div>
        </div>
        <span className={`rounded-[10px] px-2.5 py-1 text-xs font-semibold whitespace-nowrap ${badgeClass}`}>{t(badgeLabel)}</span>
      </div>

      {twoCols && wait && (
        <div className={`grid ${rowGrid} items-center gap-x-3 border-t border-line pt-2 pb-1 text-xs text-muted`}>
          <span />
          <span className="text-right whitespace-nowrap">{dayColLabel}</span>
          <span className="text-right font-semibold whitespace-nowrap text-brand">{t('advice.wait', { date: shortDay(wait.on) })}</span>
        </div>
      )}

      {dataRow(
        'lowest',
        twoCols ? t('advice.lowest') : t('advice.lowestOn', { date: shortDay(day.lowest_on) }),
        brief(day.lowest_balance),
        Number(day.lowest_balance) < 0 ? 'text-expense' : 'text-ink',
        wait ? brief(wait.lowest_balance) : undefined,
        !twoCols,
      )}

      {hasGoals && isNo && (
        <>
          {dataRow(
            'from-goals',
            t('advice.fromGoals'),
            brief(day.from_goals),
            Number(day.from_goals) > 0 ? 'text-expense' : 'text-ink',
            wait ? (Number(wait.from_goals) === 0 ? '0' : brief(wait.from_goals)) : undefined,
          )}
          {day.delays.map((delay) =>
            dataRow(
              `delay-${delay.goal_id}`,
              delay.name,
              delay.months !== null ? t('advice.late', { count: delay.months }) : t('advice.missing', { amount: brief(delay.amount) }),
              'text-expense',
              t('advice.same'),
            ),
          )}
        </>
      )}

      {hasGoals && !isNo && (
        <>
          {dataRow('reserved', t('advice.reserved'), brief(day.reserved_for_goals), 'text-ink', wait ? brief(wait.reserved_for_goals) : undefined)}
          {dataRow('free', t('advice.free'), brief(day.free), 'text-ink', wait ? brief(wait.free) : undefined)}
        </>
      )}

      {isNo && (
        <div className="pt-1 pb-2.5">
          <Button
            kind="soft"
            size="large"
            className="w-full"
            onClick={() => navigate('/goals', { state: { prefill: { name: payload.name, target_amount: payload.amount, target_date: wait?.on ?? null } } })}
          >
            {t('advice.saveFor', { name: payload.name })}
          </Button>
        </div>
      )}

      <div className="border-t border-line pt-2 text-xs text-muted">
        <div>{basis}</div>
        {payload.low_confidence && <div className="mt-1">{t('ai.lowConfidence')}</div>}
      </div>
    </div>
  )
}

/** Renders the proposed monthly category limits table. */
function LimitPlanBody({ payload }: { payload: LimitPlanPayload }) {
  const { t, money, brief } = useLocale()
  const showFreed = payload.save !== null || Number(payload.freed) > 0
  return (
    <div>
      <div className="flex justify-between pb-1 text-xs text-muted">
        <span>{t('common.category')}</span>
        <span>{t('advice.limitEach')}</span>
      </div>
      {payload.items.map((item) => (
        <div key={item.category_id} className="flex min-h-14 items-center gap-3">
          <Tile icon={item.icon} color={item.color} size={38} />
          <div className="min-w-0 flex-1">
            <div className="truncate font-medium">{item.name}</div>
            <div className="text-xs text-muted">{t('advice.usual', { amount: money(item.usual) })}</div>
          </div>
          <div className="text-right whitespace-nowrap">
            <div className="font-semibold">{money(item.limit)}</div>
            {Number(item.cut) > 0 && <div className="text-xs text-muted">{t('advice.cut', { amount: brief(item.cut) })}</div>}
          </div>
        </div>
      ))}
      {showFreed && (
        <div className="mt-1.5 flex items-center justify-between border-t border-line pt-2.5 pb-1">
          <span className="text-sm text-muted">{t('advice.freed')}</span>
          <span className="text-lg font-semibold">{money(payload.freed)}</span>
        </div>
      )}
    </div>
  )
}
