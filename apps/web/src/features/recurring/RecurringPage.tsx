import { useQuery } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { useState } from 'react'
import { api } from '../../api/client.ts'
import { useRecurring } from '../../api/queries.ts'
import type { Kind, RecurringRule, Transaction } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { amountSize, kindClass } from '../../lib/color.ts'
import { addDays, weekday } from '../../lib/dates.ts'
import { useLocale, type TextKey } from '../../lib/locale.ts'
import { allWeekdays, describeSchedule, type Frequency, type Schedule } from '../../lib/schedule.ts'
import { newId } from '../../lib/uuid.ts'
import { ask } from '../../ui/confirm.ts'
import { Button, Hero, Segmented, Stepper, Switch } from '../../ui/controls.tsx'
import { AmountField, DateField, SelectField, TextField, useAmount } from '../../ui/fields.tsx'
import { Glyph, Tile } from '../../ui/Glyph.tsx'
import { Empty, Load, PageHeader } from '../../ui/layout.tsx'
import { Modal } from '../../ui/Modal.tsx'
import { CategoryField, useChoices, useKindOptions, WalletField } from '../../ui/options.tsx'
import { showToast } from '../../ui/toast.ts'

/** Income and spending that repeats, as cards with a switch. */
export function RecurringPage() {
  const locale = useLocale()
  const { t, money, flow, soon } = locale
  const rules = useRecurring()
  const { wallets } = useChoices()
  const { run } = useAction()
  const [form, setForm] = useState<{ rule?: RecurringRule } | null>(null)
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={t('nav.recurring')}><Button icon={Plus} onClick={() => setForm({})}>{t('recurring.add')}</Button></PageHeader>
      <Load query={rules} heights={[112, 300]}>
        {(data) => (
          <>
            <Hero label={t('recurring.upcoming', { days: data.days })} value={money(data.upcoming_expense)} side={[{ label: t('recurring.upcomingIncome'), value: money(data.upcoming_income) }]} />
            {data.items.length === 0 && <Empty text={t('recurring.none')} />}
            <div className="grid grid-cols-[repeat(auto-fill,minmax(290px,1fr))] gap-3.5">
              {data.items.map((rule) => {
                const wallet = wallets.find((item) => item.id === rule.wallet_id)
                return (
                  <div key={rule.id} className="relative rounded-3xl bg-card p-4 transition-colors hover:bg-soft/70">
                    <div className="flex items-start gap-3">
                      <Tile icon={rule.category_icon} color={rule.category_color} size={48} />
                      <div className="min-w-0 flex-1">
                        {/* The button covers the card; the switch sits above it. */}
                        <button type="button" onClick={() => setForm({ rule })} className="block max-w-full truncate text-left font-semibold after:absolute after:inset-0 after:rounded-3xl">{rule.name}</button>
                        <span className="flex items-center gap-1.5 text-[13px] text-muted"><Glyph icon={wallet?.icon ?? 'wallet'} color={wallet?.color} size={14} /><span className="truncate">{rule.wallet_name}</span></span>
                      </div>
                      <span className="relative">
                        <Switch label={`${rule.name}, ${t(rule.is_active ? 'recurring.on' : 'recurring.off')}`} checked={rule.is_active} onChange={(is_active) => run(() => api.patch(`/recurring-rules/${rule.id}`, { is_active }))} />
                      </span>
                    </div>
                    <div className="mt-3 flex min-h-10 items-end justify-between gap-3">
                      <span className="text-lg font-medium whitespace-nowrap"><span className={`${amountSize(flow(rule.kind, rule.amount))} ${rule.is_active ? kindClass(rule.kind) : 'text-muted'}`}>{flow(rule.kind, rule.amount)}</span></span>
                      <span className="text-right text-[13px] leading-snug">
                        <span className="block">{describeSchedule(rule, locale)}</span>
                        {rule.is_active && <span className="block text-muted">{t('recurring.nextOn', { date: soon(rule.next_run_on).toLowerCase() })}</span>}
                      </span>
                    </div>
                  </div>
                )
              })}
            </div>
          </>
        )}
      </Load>
      {form && <RuleForm rule={form.rule} onClose={() => setForm(null)} />}
    </div>
  )
}

const units: Record<Frequency, TextKey> = { day: 'freq.days', week: 'freq.weeks', month: 'freq.months', year: 'freq.years' }
const presets: [TextKey, number[]][] = [['freq.everyDay', allWeekdays], ['freq.weekdays', [1, 2, 3, 4, 5]], ['freq.weekend', [6, 7]]]

function RuleForm({ rule, onClose }: { rule?: RecurringRule; onClose: () => void }) {
  const locale = useLocale()
  const { t, today, money, weekdayName, dayTitle } = locale
  const { run, pending } = useAction()
  const { wallets, categories, defaultWallet } = useChoices()
  const kinds = useKindOptions()
  const [id] = useState(newId)
  const [kind, setKind] = useState<Kind>(rule?.kind ?? 'expense')
  const [name, setName] = useState(rule?.name ?? '')
  const amount = useAmount(rule?.amount)
  const [categoryId, setCategoryId] = useState(rule?.category_id ?? '')
  const [picked, setPicked] = useState(rule?.wallet_id)
  const walletId = picked ?? defaultWallet?.id ?? ''
  const [frequency, setFrequency] = useState<Frequency>(rule?.frequency ?? 'month')
  const [every, setEvery] = useState(rule?.every ?? 1)
  const [weekdays, setWeekdays] = useState(rule?.weekdays ?? allWeekdays)
  const [monthDay, setMonthDay] = useState(rule?.month_day ?? Number(today.slice(8)))
  const [start, setStart] = useState<string | null>(null)

  const byWeekday = frequency === 'week' || (frequency === 'day' && every === 1)
  const schedule: Schedule = {
    frequency, every,
    weekdays: byWeekday && !(frequency === 'day' && weekdays.length === 7) ? weekdays : null,
    month_day: frequency === 'month' || frequency === 'year' ? monthDay : null,
  }
  // The server calculates the next run, so the form always shows what will really happen.
  const startOn = start ?? (rule && rule.next_run_on >= today ? undefined : addDays(today, 1))
  const scheduleChanged = !rule || start !== null || JSON.stringify([rule.frequency, rule.every, rule.weekdays, rule.month_day]) !== JSON.stringify([frequency, every, schedule.weekdays, schedule.month_day])
  const preview = useQuery({
    queryKey: ['/recurring-rules/preview', schedule, startOn],
    queryFn: async () => (await api.post<{ next_run_on: string }>('/recurring-rules/preview', { ...schedule, start_on: startOn ?? today })).data,
    enabled: scheduleChanged,
  })
  const next = scheduleChanged ? preview.data?.next_run_on : rule?.next_run_on

  const pickFrequency = (value: Frequency) => {
    setFrequency(value)
    setEvery(1)
    if (value === 'week') setWeekdays([weekday(today)])
    if (value === 'day') setWeekdays(allWeekdays)
  }
  const toggle = (day: number) => {
    const rest = weekdays.includes(day) ? weekdays.filter((item) => item !== day) : [...weekdays, day].toSorted()
    // At least one day must stay selected.
    if (rest.length > 0) setWeekdays(rest)
  }
  const save = async () => {
    if (!name.trim()) return showToast({ kind: 'error', text: t('err.nameRequired') })
    if (!amount.value) return showToast({ kind: 'error', text: t(amount.problem) })
    const body = {
      kind, name: name.trim(), amount: amount.amount, category_id: categoryId || null, wallet_id: walletId || null,
      ...(scheduleChanged ? { ...schedule, start_on: startOn ?? today } : {}),
    }
    if (await run(() => (rule ? api.patch(`/recurring-rules/${rule.id}`, body) : api.post('/recurring-rules', { id, ...body })), { done: t('recurring.saved') })) onClose()
  }
  const runNow = async () => {
    if (!rule) return
    const done = (data: Transaction) => t('recurring.ran', { name: rule.name, amount: money(data.amount) })
    if (await run(() => api.post<Transaction>(`/recurring-rules/${rule.id}/run`, { transaction_id: id }), { done })) onClose()
  }
  const remove = async () => {
    if (!rule || !(await ask({ title: t('recurring.deleteAsk', { name: rule.name }), text: t('recurring.deleteText'), yes: t('common.delete') }))) return
    if (await run(() => api.delete(`/recurring-rules/${rule.id}`), { done: t('recurring.deleted') })) onClose()
  }
  return (
    <Modal
      title={t(rule ? 'recurring.title' : 'recurring.add')}
      onClose={onClose}
      onSubmit={save}
      dirty={!rule && (name !== '' || amount.text !== '')}
      footer={
        <>
          {rule ? (
            <>
              <Button kind="danger" size="large" className="flex-none!" disabled={pending} onClick={remove}>{t('common.delete')}</Button>
              <Button kind="soft" size="large" disabled={pending} onClick={runNow}>{t('recurring.runNow')}</Button>
            </>
          ) : (
            <Button kind="soft" size="large" onClick={onClose}>{t('common.cancel')}</Button>
          )}
          <Button type="submit" size="large" disabled={pending}>{t('common.save')}</Button>
        </>
      }
    >
      <Segmented label={t('tx.kind')} options={kinds} value={kind} onChange={(value) => { setKind(value); setCategoryId('') }} />
      <div className="grid gap-x-3 gap-y-4 sm:grid-cols-2">
        <TextField label={t('common.name')} value={name} onChange={setName} maxLength={100} />
        <AmountField label={t('common.amount')} state={amount} />
        <CategoryField value={categoryId} onChange={setCategoryId} kind={kind} categories={categories} />
        <WalletField value={walletId} onChange={setPicked} wallets={wallets} />
      </div>
      <div className="mt-1 flex items-center justify-between gap-4">
        <h3 className="font-semibold">{t('recurring.repeat')}</h3>
        <span className="text-right text-sm text-muted">{describeSchedule(schedule, locale)}</span>
      </div>
      <div className="flex flex-col gap-2.5">
        <Segmented
          label={t('recurring.repeat')}
          options={[{ value: 'day', label: t('freq.day') }, { value: 'week', label: t('freq.week') }, { value: 'month', label: t('freq.month') }, { value: 'year', label: t('freq.year') }]}
          value={frequency}
          onChange={pickFrequency}
        />
        {frequency === 'day' && every === 1 && (
          <div className="grid grid-cols-3 gap-2">
            {presets.map(([label, days]) => {
              const active = days.join() === weekdays.join()
              return <button key={label} type="button" aria-pressed={active} onClick={() => setWeekdays(days)} className={`min-h-11 rounded-2xl text-sm font-medium ${active ? 'bg-soft text-brand' : 'bg-card hover:bg-soft'}`}>{t(label)}</button>
            })}
          </div>
        )}
        {byWeekday && (
          <div className="grid grid-cols-7 gap-1.5">
            {allWeekdays.map((day) => {
              const active = weekdays.includes(day)
              return <button key={day} type="button" aria-pressed={active} onClick={() => toggle(day)} className={`min-h-12 rounded-2xl text-sm ${active ? 'bg-brand font-semibold text-white' : 'bg-card font-medium hover:bg-soft'}`}>{weekdayName(day)}</button>
            })}
          </div>
        )}
        {(frequency === 'month' || frequency === 'year') && (
          <div className="grid gap-3 sm:grid-cols-2">
            <SelectField label={t('recurring.monthDay')} value={String(monthDay)} onChange={(value) => setMonthDay(Number(value))}>
              {Array.from({ length: 31 }, (_, index) => <option key={index} value={index + 1}>{index + 1}</option>)}
            </SelectField>
            <DateField label={t('common.from')} value={start ?? next ?? today} min={today} onChange={(day) => { setStart(day); if (frequency === 'year') setMonthDay(Number(day.slice(8))) }} />
          </div>
        )}
        <Stepper label={t('recurring.every')} text={t(units[frequency], { count: every })} value={every} min={1} max={99} onChange={setEvery} decrease={`${t('recurring.every')} −1`} increase={`${t('recurring.every')} +1`} />
        <div className="flex min-h-13 items-center justify-between rounded-[18px] bg-card px-4">
          <span className="text-muted">{t('recurring.next')}</span>
          <span aria-live="polite" className="font-semibold">{next ? dayTitle(next) : '–'}</span>
        </div>
      </div>
    </Modal>
  )
}
