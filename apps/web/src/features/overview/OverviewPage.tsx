import { Check, ChevronRight, Eye, EyeOff } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { api } from '../../api/client.ts'
import { useGoals, useOverview, useRecurring } from '../../api/queries.ts'
import type { Goal, Overview, Profile, QuickEntry, RecurringRule } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { kindClass } from '../../lib/color.ts'
import { daysBetween, monthOf } from '../../lib/dates.ts'
import { useLocale } from '../../lib/locale.ts'
import { newId } from '../../lib/uuid.ts'
import { CategoryBars, MonthBars } from '../../ui/charts.tsx'
import { Button, IconButton, Progress } from '../../ui/controls.tsx'
import { Tile } from '../../ui/Glyph.tsx'
import { Card, Empty, Load, Row, Section } from '../../ui/layout.tsx'
import { MonthPicker } from '../../ui/MonthPicker.tsx'
import { NoticeBell } from '../notices/NoticeBell.tsx'
import { TransactionForm } from '../transactions/TransactionForm.tsx'
import { TransactionRows } from '../transactions/TransactionRows.tsx'
import { WalletForm } from '../wallets/WalletForm.tsx'

const hiddenKey = 'simo.hideAmounts'
const dots = '••••••'

/** The first page: compact toolbar, 4 KPI cards, and a 3-column bento dashboard. */
export function OverviewPage({ profile }: { profile: Profile }) {
  const { t, today } = useLocale()
  const [month, setMonth] = useState(monthOf(today))
  const [hidden, setHidden] = useState(() => localStorage.getItem(hiddenKey) === '1')
  const overview = useOverview(month)
  const goals = useGoals().data?.items ?? []
  const recurring = useRecurring().data
  const { has_wallet: hasWallet, has_transaction: hasTransaction } = profile.onboarding
  const starting = !(hasWallet && hasTransaction)
  const hide = () => {
    localStorage.setItem(hiddenKey, hidden ? '0' : '1')
    setHidden(!hidden)
  }
  return (
    <div className="flex flex-col gap-3.5">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <h1 className="text-xl font-semibold tracking-tight">{t('nav.overview')}</h1>
          <MonthPicker value={month} onChange={setMonth} className="min-h-9! rounded-xl! border border-line bg-white px-3! py-1! text-xs! hover:bg-card" />
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {!starting && overview.data && overview.data.quick_entries.length > 0 && (
            <div className="hidden md:block">
              <QuickChips entries={overview.data.quick_entries} />
            </div>
          )}
          <IconButton
            icon={hidden ? EyeOff : Eye}
            label={t(hidden ? 'home.show' : 'home.hide')}
            size={18}
            onClick={hide}
            className="size-9! rounded-xl! border border-line bg-white text-muted hover:bg-card"
          />
          <NoticeBell />
        </div>
      </header>
      {!starting && overview.data && overview.data.quick_entries.length > 0 && (
        <div className="md:hidden">
          <QuickChips entries={overview.data.quick_entries} />
        </div>
      )}
      <Load query={overview} heights={[92, 360]}>
        {(data) => (
          <>
            <KpiRow data={data} hidden={hidden} />
            {starting ? (
              <GettingStarted hasWallet={hasWallet} />
            ) : (
              <Panels data={data} month={month} hidden={hidden} goals={goals} rules={recurring?.items ?? []} days={recurring?.days ?? 30} />
            )}
          </>
        )}
      </Load>
    </div>
  )
}

/** Four compact KPI cards across the top of the overview. */
function KpiRow({ data, hidden }: { data: Overview; hidden: boolean }) {
  const { t, money, flow } = useLocale()
  const show = (text: string) => (hidden ? dots : text)
  const income = Number(data.income)
  const net = income - Number(data.expense)
  const saveRate = income > 0 ? Math.round((net / income) * 100) : null
  return (
    <section className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <Link to="/wallets" className="rounded-2xl bg-brand px-4 py-3 text-white transition-opacity hover:opacity-95">
        <span className="flex items-center justify-between text-xs text-white/85">
          <span>{t('wallet.total')}</span>
          <ChevronRight aria-hidden="true" size={14} />
        </span>
        <span className="mt-1 block truncate text-2xl font-semibold tracking-tight">{show(money(data.total_assets))}</span>
      </Link>
      <div className="rounded-2xl border border-line bg-white px-4 py-3">
        <div className="text-xs text-muted">{t('common.income')}</div>
        <div className="mt-1 truncate text-2xl font-semibold tracking-tight text-income">{show(flow('income', data.income))}</div>
      </div>
      <div className="rounded-2xl border border-line bg-white px-4 py-3">
        <div className="text-xs text-muted">{t('common.expense')}</div>
        <div className="mt-1 truncate text-2xl font-semibold tracking-tight text-expense">{show(flow('expense', data.expense))}</div>
      </div>
      <div className="rounded-2xl border border-line bg-white px-4 py-3">
        <div className="flex items-center justify-between gap-2 text-xs text-muted">
          <span>{t('common.cashFlow')}</span>
          {saveRate !== null && !hidden && (
            <span className={`rounded px-1.5 py-0.5 text-[11px] font-semibold ${net >= 0 ? 'bg-gain-soft text-gain-ink' : 'bg-loss-soft text-loss-ink'}`}>
              {saveRate}%
            </span>
          )}
        </div>
        <div className="mt-1 truncate text-2xl font-semibold tracking-tight text-ink">{show(money(net))}</div>
      </div>
    </section>
  )
}

/** Compact quick-entry chips shown inline in the overview toolbar. */
function QuickChips({ entries }: { entries: QuickEntry[] }) {
  const { t, brief, money } = useLocale()
  const { run } = useAction()
  const [busy, setBusy] = useState<string | null>(null)
  const record = async (entry: QuickEntry) => {
    setBusy(entry.id)
    await run(() => api.post(`/quick-entries/${entry.id}/record`, { transaction_id: newId() }), { done: t('tx.savedIn', { amount: money(entry.amount), category: entry.name }) })
    setBusy(null)
  }
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <span className="mr-0.5 text-xs text-muted">{t('home.quick')}:</span>
      {entries.map((entry) => (
        <button
          key={entry.id}
          type="button"
          disabled={busy !== null}
          onClick={() => record(entry)}
          className="flex h-8 items-center gap-1.5 rounded-full border border-line bg-white px-2.5 text-xs font-medium transition-colors hover:border-brand hover:bg-soft/60 disabled:opacity-60"
        >
          <span className="size-2 shrink-0 rounded-full" style={{ backgroundColor: entry.category_color ?? '#0b6f67' }} />
          <span className="max-w-28 truncate">{entry.name}</span>
          <span className="text-muted">{brief(entry.amount)}</span>
        </button>
      ))}
    </div>
  )
}

interface PanelsProps {
  data: Overview
  month: string
  hidden: boolean
  goals: Goal[]
  rules: RecurringRule[]
  days: number
}

/** Three-column bento grid showing categories, wallets, chart, goals, upcoming and recent transactions. */
function Panels({ data, month, hidden, goals, rules, days }: PanelsProps) {
  const { t, money, flow, soon, today } = useLocale()
  const navigate = useNavigate()
  const show = (text: string) => (hidden ? dots : text)
  const upcoming = rules
    .filter((rule) => rule.is_active && daysBetween(today, rule.next_run_on) <= days)
    .toSorted((a, b) => a.next_run_on.localeCompare(b.next_run_on))
    .slice(0, 4)
  const open = goals.filter((goal) => !goal.completed_on).slice(0, 4)
  return (
    <div className="grid items-start gap-3 xl:grid-cols-12">
      {/* Left column: Categories + Wallets */}
      <div className="flex min-w-0 flex-col gap-3 xl:col-span-4">
        <div className="rounded-2xl border border-line bg-white p-4">
          <PanelTitle title={t('home.byCategory')} to="/stats" />
          {data.categories.length > 0 ? <CategoryBars items={data.categories} onPick={(id) => navigate(`/categories/${id}`)} /> : <Empty text={t('home.noSpending')} />}
        </div>
        <div className="rounded-2xl border border-line bg-white p-4">
          <PanelTitle title={t('nav.wallets')} to="/wallets" />
          <div className="divide-y divide-line/70">
            {data.wallets.map((wallet) => (
              <Row key={wallet.id} icon={<Tile icon={wallet.icon} color={wallet.color} size={32} />} title={wallet.name} amount={show(money(wallet.balance))} onClick={() => navigate(`/wallets/${wallet.id}`)} />
            ))}
          </div>
        </div>
      </div>

      {/* Center column: Monthly chart + Goals & Upcoming */}
      <div className="flex min-w-0 flex-col gap-3 xl:col-span-5">
        <div className="rounded-2xl border border-line bg-white p-4">
          <PanelTitle title={t('home.byMonth')} to="/stats" />
          <MonthBars items={data.expense_by_month} selected={month} hidden={hidden} />
        </div>
        {(open.length > 0 || upcoming.length > 0) && (
          <div className={`grid gap-3 ${open.length > 0 && upcoming.length > 0 ? 'md:grid-cols-2' : ''}`}>
            {open.length > 0 && (
              <div className="rounded-2xl border border-line bg-white p-4">
                <PanelTitle title={t('nav.goals')} to="/goals" />
                <div className="flex flex-col gap-2">
                  {open.map((goal) => {
                    const percent = Number(goal.target_amount) > 0 ? (Number(goal.saved) / Number(goal.target_amount)) * 100 : 0
                    return (
                      <button key={goal.id} type="button" onClick={() => navigate(`/goals/${goal.id}`)} className="-mx-2 flex min-h-13 w-[calc(100%+16px)] items-center gap-2.5 rounded-xl px-2 text-left hover:bg-soft/60">
                        <Tile icon={goal.icon} color={goal.color} size={32} />
                        <span className="min-w-0 flex-1">
                          <span className="mb-1 flex justify-between gap-2 text-sm"><span className="truncate font-medium">{goal.name}</span><span className="font-semibold">{Math.floor(percent)}%</span></span>
                          <Progress percent={percent} height={8} />
                        </span>
                      </button>
                    )
                  })}
                </div>
              </div>
            )}
            {upcoming.length > 0 && (
              <div className="rounded-2xl border border-line bg-white p-4">
                <PanelTitle title={t('home.upcoming')} to="/recurring" />
                <div className="divide-y divide-line/70">
                  {upcoming.map((rule) => (
                    <Row
                      key={rule.id}
                      icon={<Tile icon={rule.category_icon} color={rule.category_color} size={32} />}
                      title={rule.name}
                      detail={soon(rule.next_run_on)}
                      amount={flow(rule.kind, rule.amount)}
                      amountClass={kindClass(rule.kind)}
                    />
                  ))}
                </div>
              </div>
            )}
          </div>
        )}
      </div>

      {/* Right column: Recent transactions with internal scroll */}
      <div className="min-w-0 rounded-2xl border border-line bg-white p-4 xl:col-span-3">
        <PanelTitle title={t('home.recent')} to="/transactions" />
        {data.recent_transactions.length > 0 ? (
          <div className="max-h-[540px] overflow-y-auto pr-1">
            <TransactionRows items={data.recent_transactions} />
          </div>
        ) : (
          <Empty text={t('home.noSpending')} />
        )}
      </div>
    </div>
  )
}

/** Compact header row inside each dashboard bento card. */
function PanelTitle({ title, to }: { title: string; to: string }) {
  return (
    <div className="mb-2 flex items-center justify-between gap-2">
      <h2 className="text-sm font-semibold text-ink">{title}</h2>
      <Link to={to} aria-label={title} className="flex size-7 items-center justify-center rounded-lg text-muted hover:bg-card hover:text-brand">
        <ChevronRight aria-hidden="true" size={16} />
      </Link>
    </div>
  )
}

/** Two steps that make the app useful for a new account. */
function GettingStarted({ hasWallet }: { hasWallet: boolean }) {
  const { t } = useLocale()
  const navigate = useNavigate()
  const [open, setOpen] = useState<number | null>(null)
  const steps = [[t('home.stepWallet'), hasWallet], [t('home.stepFirst'), false]] as const
  const next = steps.findIndex(([, done]) => !done)
  return (
    <Section title={t('home.start')}>
      <Card className="p-3">
        {steps.map(([title, done], index) => (
          <button
            key={title}
            type="button"
            disabled={done || (index === 1 && !hasWallet)}
            onClick={() => setOpen(index)}
            className={`flex min-h-16 w-full items-center gap-4 rounded-[20px] px-3 text-left ${index === next ? 'bg-white' : ''} enabled:hover:bg-soft`}
          >
            <span className={`flex size-9 items-center justify-center rounded-full font-semibold ${done || index === next ? 'bg-brand text-white' : 'bg-soft text-brand'}`}>
              {done ? <Check aria-hidden="true" size={18} strokeWidth={2.6} /> : index + 1}
            </span>
            <span className={`flex-1 font-medium ${done ? 'text-muted line-through' : ''}`}>{title}</span>
          </button>
        ))}
      </Card>
      <Button kind="soft" size="large" className="mt-4 w-full" onClick={() => navigate('/assistant')}>{t('home.orAssistant')}</Button>
      {open === 0 && <WalletForm starter onClose={() => setOpen(null)} />}
      {open === 1 && <TransactionForm onClose={() => setOpen(null)} />}
    </Section>
  )
}
