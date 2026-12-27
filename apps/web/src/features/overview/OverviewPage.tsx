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
import { Card, Empty, Load, PageHeader, Row, Section } from '../../ui/layout.tsx'
import { MonthPicker } from '../../ui/MonthPicker.tsx'
import { NoticeBell } from '../notices/NoticeBell.tsx'
import { TransactionForm } from '../transactions/TransactionForm.tsx'
import { TransactionRows } from '../transactions/TransactionRows.tsx'
import { WalletForm } from '../wallets/WalletForm.tsx'

const hiddenKey = 'simo.hideAmounts'

/** The first page: total assets, quick entries, charts and the latest activity. */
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
    <div className="flex flex-col gap-6">
      <PageHeader title={t('nav.overview')}>
        <NoticeBell />
      </PageHeader>
      <Load query={overview} heights={[184, 64, 320]}>
        {(data) => (
          <>
            <AssetsHero data={data} month={month} onMonth={setMonth} hidden={hidden} onHide={hide} />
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

const dots = '••••••'

/** What the user owns now, with the money that came and went in the chosen month. */
function AssetsHero({ data, month, onMonth, hidden, onHide }: { data: Overview; month: string; onMonth: (month: string) => void; hidden: boolean; onHide: () => void }) {
  const { t, money, flow } = useLocale()
  const show = (text: string) => (hidden ? dots : text)
  const net = Number(data.income) - Number(data.expense)
  return (
    <section className="rounded-[28px] bg-brand px-6 pt-3 pb-6 text-white">
      <div className="flex items-center justify-between">
        <MonthPicker value={month} onChange={onMonth} className="-ml-4 hover:bg-white/15" />
        <IconButton icon={hidden ? EyeOff : Eye} label={t(hidden ? 'home.show' : 'home.hide')} onClick={onHide} className="-mr-2 hover:bg-white/15!" />
      </div>
      <div className="flex flex-wrap items-end justify-between gap-x-12 gap-y-4">
        <Link to="/wallets" className="-mx-2 rounded-2xl px-2 hover:bg-white/10">
          <span className="flex items-center gap-1 text-sm">{t('wallet.total')}<ChevronRight aria-hidden="true" size={16} /></span>
          <span className="block text-[34px] leading-tight font-semibold tracking-tight">{show(money(data.total_assets))}</span>
        </Link>
        <div className="flex flex-wrap gap-x-12 gap-y-2">
          {[[t('common.income'), flow('income', data.income)], [t('common.expense'), flow('expense', data.expense)], [t('common.cashFlow'), money(net)]].map(([name, text]) => (
            <div key={name}>
              <div className="text-sm">{name}</div>
              <div className="text-lg leading-tight font-semibold">{show(text ?? '')}</div>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}

function QuickButtons({ entries }: { entries: QuickEntry[] }) {
  const { t, brief, money } = useLocale()
  const { run } = useAction()
  const [busy, setBusy] = useState<string | null>(null)
  const record = async (entry: QuickEntry) => {
    setBusy(entry.id)
    await run(() => api.post(`/quick-entries/${entry.id}/record`, { transaction_id: newId() }), { done: t('tx.savedIn', { amount: money(entry.amount), category: entry.name }) })
    setBusy(null)
  }
  return (
    <Section title={t('home.quick')} to="/categories#quick">
      <div className="grid grid-cols-[repeat(auto-fit,minmax(170px,1fr))] gap-3">
        {entries.map((entry) => (
          <button key={entry.id} type="button" disabled={busy !== null} onClick={() => record(entry)} className="flex min-h-16 items-center gap-3 rounded-[20px] bg-card px-3.5 text-left transition-colors hover:bg-soft disabled:opacity-60">
            <Tile icon={entry.category_icon} color={entry.category_color} size={38} />
            <span className="min-w-0 flex-1 truncate font-medium">{entry.name}</span>
            <span className="text-muted">{brief(entry.amount)}</span>
          </button>
        ))}
      </div>
    </Section>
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

function Panels({ data, month, hidden, goals, rules, days }: PanelsProps) {
  const { t, money, flow, soon, today } = useLocale()
  const navigate = useNavigate()
  const show = (text: string) => (hidden ? dots : text)
  const upcoming = rules
    .filter((rule) => rule.is_active && daysBetween(today, rule.next_run_on) <= days)
    .toSorted((a, b) => a.next_run_on.localeCompare(b.next_run_on))
    .slice(0, 3)
  const open = goals.filter((goal) => !goal.completed_on).slice(0, 3)
  return (
    <>
      {data.quick_entries.length > 0 && <QuickButtons entries={data.quick_entries} />}
      <div className="grid items-start gap-x-7 gap-y-6 lg:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-6">
          <Section title={t('home.byCategory')} to="/stats">
            <Card className="px-5 py-3">
              {data.categories.length > 0 ? <CategoryBars items={data.categories} onPick={(id) => navigate(`/categories/${id}`)} /> : <Empty text={t('home.noSpending')} />}
            </Card>
          </Section>
          {open.length > 0 && (
            <Section title={t('nav.goals')} to="/goals">
              <Card className="px-5 py-3">
                {open.map((goal) => {
                  const percent = Number(goal.target_amount) > 0 ? (Number(goal.saved) / Number(goal.target_amount)) * 100 : 0
                  return (
                    <button key={goal.id} type="button" onClick={() => navigate(`/goals/${goal.id}`)} className="-mx-2 flex min-h-16 w-[calc(100%+16px)] items-center gap-3.5 rounded-2xl px-2 text-left hover:bg-soft/70">
                      <Tile icon={goal.icon} color={goal.color} size={36} />
                      <span className="min-w-0 flex-1">
                        <span className="mb-1.5 flex justify-between gap-2"><span className="truncate font-medium">{goal.name}</span><span className="font-semibold">{Math.floor(percent)}%</span></span>
                        <Progress percent={percent} height={10} />
                      </span>
                    </button>
                  )
                })}
              </Card>
            </Section>
          )}
        </div>
        <div className="flex min-w-0 flex-col gap-6">
          <Section title={t('home.byMonth')} to="/stats">
            <Card className="px-4 py-4"><MonthBars items={data.expense_by_month} selected={month} hidden={hidden} /></Card>
          </Section>
          <Section title={t('nav.wallets')} to="/wallets">
            <Card className="px-5 py-2">
              {data.wallets.map((wallet) => (
                <Row key={wallet.id} icon={<Tile icon={wallet.icon} color={wallet.color} size={36} />} title={wallet.name} amount={show(money(wallet.balance))} onClick={() => navigate(`/wallets/${wallet.id}`)} />
              ))}
            </Card>
          </Section>
          {upcoming.length > 0 && (
            <Section title={t('home.upcoming')} to="/recurring">
              <Card className="px-5 py-2">
                {upcoming.map((rule) => (
                  <Row
                    key={rule.id}
                    icon={<Tile icon={rule.category_icon} color={rule.category_color} size={36} />}
                    title={rule.name}
                    detail={soon(rule.next_run_on)}
                    amount={flow(rule.kind, rule.amount)}
                    amountClass={kindClass(rule.kind)}
                  />
                ))}
              </Card>
            </Section>
          )}
        </div>
      </div>
      {data.recent_transactions.length > 0 && (
        <Section title={t('home.recent')} to="/transactions">
          <TransactionRows items={data.recent_transactions} />
        </Section>
      )}
    </>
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
