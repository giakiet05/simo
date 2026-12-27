import { Plus } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useLocation, useNavigate, useParams } from 'react-router'
import { api } from '../../api/client.ts'
import { useGoal, useGoals } from '../../api/queries.ts'
import type { Goal, Look } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { kindClass } from '../../lib/color.ts'
import { addMonths, monthOf, monthRange } from '../../lib/dates.ts'
import { maxBalance } from '../../lib/formula.ts'
import { useLocale } from '../../lib/locale.ts'
import { newId } from '../../lib/uuid.ts'
import { ask } from '../../ui/confirm.ts'
import { Button, DeleteButton, EditButton, Hero, IconButton, Ring, Switch } from '../../ui/controls.tsx'
import { AmountField, DateField, Field, TextField, useAmount } from '../../ui/fields.tsx'
import { Tile } from '../../ui/Glyph.tsx'
import { Empty, Fact, Load, PageHeader, Panel, Row } from '../../ui/layout.tsx'
import { LookFields, NameField } from '../../ui/LookField.tsx'
import { Modal } from '../../ui/Modal.tsx'
import { showToast } from '../../ui/toast.ts'
import { X } from 'lucide-react'

/** Prefill values passed via router state from spending advice. */
export interface GoalPrefill {
  name: string
  target_amount: string
  target_date: string | null
}

type Open = { form: 'goal'; goal?: Goal; prefill?: GoalPrefill } | { form: 'deposit' | 'withdraw'; goal: Goal } | null

const percentOf = (goal: Goal) => (Number(goal.target_amount) > 0 ? (Number(goal.saved) / Number(goal.target_amount)) * 100 : 0)

/** Savings goals as rings, with the selected goal below. */
export function GoalsPage() {
  const { t, money, ratio, date } = useLocale()
  const navigate = useNavigate()
  const location = useLocation()
  const { id } = useParams()
  const goals = useGoals()
  const initialPrefill = (location.state as { prefill?: GoalPrefill } | null)?.prefill
  const [open, setOpen] = useState<Open>(() => (initialPrefill ? { form: 'goal', prefill: initialPrefill } : null))
  useEffect(() => {
    if (initialPrefill) navigate(location.pathname, { replace: true, state: null })
  }, [initialPrefill, location.pathname, navigate])
  const sum = (items: Goal[], field: 'saved' | 'target_amount') => items.reduce((total, goal) => total + Number(goal[field]), 0)
  const close = () => setOpen(null)
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={t('nav.goals')}><Button icon={Plus} onClick={() => setOpen({ form: 'goal' })}>{t('goal.add')}</Button></PageHeader>
      <Load query={goals} heights={[112, 250, 260]}>
        {({ items }) => {
          const selected = items.find((goal) => goal.id === id) ?? items[0]
          if (!selected) return <Empty text={t('goal.none')} />
          return (
            <>
              <Hero label={t('goal.saved')} value={money(sum(items, 'saved'))} side={[{ label: t('goal.target'), value: money(sum(items, 'target_amount')) }]} />
              <div className="grid grid-cols-[repeat(auto-fill,minmax(240px,1fr))] gap-3.5">
                {items.map((goal) => (
                  <button
                    key={goal.id}
                    type="button"
                    aria-pressed={goal.id === selected.id}
                    onClick={() => navigate(`/goals/${goal.id}`)}
                    className={`flex flex-col items-center gap-4 rounded-3xl border-3 bg-card px-4 py-4 transition-colors hover:bg-soft/70 ${goal.id === selected.id ? 'border-soft' : 'border-transparent'}`}
                  >
                    <span className="flex max-w-full items-center gap-2.5"><Tile icon={goal.icon} color={goal.color} size={34} /><span className="truncate font-medium">{goal.name}</span></span>
                    <Ring percent={percentOf(goal)} />
                    <span className="text-sm text-muted">{goal.completed_on ? t('goal.completedOn', { date: date(goal.completed_on) }) : ratio(goal.saved, goal.target_amount)}</span>
                  </button>
                ))}
              </div>
              <GoalPanel key={selected.id} goal={selected} onOpen={setOpen} />
            </>
          )
        }}
      </Load>
      {open?.form === 'goal' && <GoalForm goal={open.goal} prefill={open.prefill} onClose={close} />}
      {open && open.form !== 'goal' && <EntryForm goal={open.goal} direction={open.form} onClose={close} />}
    </div>
  )
}

function GoalPanel({ goal, onOpen }: { goal: Goal; onOpen: (open: Open) => void }) {
  const { t, money, date, signed } = useLocale()
  const navigate = useNavigate()
  const { run } = useAction()
  const detail = useGoal(goal.id)
  const remove = async () => {
    if (!(await ask({ title: t('goal.deleteAsk', { name: goal.name }), text: t('goal.deleteText'), yes: t('common.delete') }))) return
    if (await run(() => api.delete(`/goals/${goal.id}`), { done: t('goal.deleted') })) navigate('/goals')
  }
  const removeEntry = async (entryId: string) => {
    if (await ask({ title: t('goal.entryDeleteAsk'), yes: t('common.delete') })) await run(() => api.delete(`/goal-entries/${entryId}`), { done: t('goal.entryDeleted') })
  }
  return (
    <Panel>
      <div className="flex flex-wrap items-center gap-3">
        <Tile icon={goal.icon} color={goal.color} size={42} />
        <h2 className="min-w-40 flex-1 truncate text-lg font-semibold">{goal.name}</h2>
        <div className="flex items-center gap-2">
          <Button kind="soft" disabled={Number(goal.saved) <= 0} onClick={() => onOpen({ form: 'withdraw', goal })}>{t('goal.withdraw')}</Button>
          <Button onClick={() => onOpen({ form: 'deposit', goal })}>{t('goal.deposit')}</Button>
          <EditButton label={t('goal.edit')} onClick={() => onOpen({ form: 'goal', goal })} />
          <DeleteButton label={t('common.delete')} onClick={remove} />
        </div>
      </div>
      <div className="mt-4 text-sm text-muted">{t('goal.saved')}</div>
      <div className="text-[28px] leading-tight font-semibold tracking-tight">{money(goal.saved)}</div>
      <div className="mt-3 flex flex-wrap gap-x-10 gap-y-2">
        <Fact label={t('goal.missing')}>{Number(goal.missing) > 0 ? money(goal.missing) : t('goal.full')}</Fact>
        {goal.target_date && <Fact label={t('goal.deadline')}>{date(goal.target_date)}</Fact>}
        {goal.monthly_needed !== null && Number(goal.missing) > 0 && <Fact label={t('goal.monthly')}>{money(goal.monthly_needed)}</Fact>}
      </div>
      {goal.note && <p className="mt-3 text-muted">{goal.note}</p>}
      <h3 className="mt-5 mb-1 font-semibold">{t('common.history')}</h3>
      <Load query={detail} heights={[120]}>
        {({ entries }) =>
          entries.length === 0 ? <Empty text={t('common.empty')} /> : entries.map((entry) => {
            const deposit = entry.direction === 'deposit'
            return (
              <Row
                key={entry.id}
                icon={<Tile icon="money" color={deposit ? '#1F9254' : '#5F6C78'} />}
                title={entry.note || t(deposit ? 'goal.deposit' : 'goal.withdrawLong')}
                detail={date(entry.occurred_on)}
                amount={signed(deposit ? entry.amount : -Number(entry.amount))}
                amountClass={kindClass(deposit ? 'income' : 'expense')}
              >
                <IconButton icon={X} size={18} label={t('common.delete')} className="text-muted" onClick={() => removeEntry(entry.id)} />
              </Row>
            )
          })
        }
      </Load>
    </Panel>
  )
}

function GoalForm({ goal, prefill, onClose }: { goal?: Goal; prefill?: GoalPrefill; onClose: () => void }) {
  const { t, today } = useLocale()
  const { run, pending } = useAction()
  const [id] = useState(newId)
  const [name, setName] = useState(goal?.name ?? prefill?.name ?? '')
  const [look, setLook] = useState<Look>(goal ?? { icon: 'shield', color: '#1F9254' })
  const target = useAmount(goal?.target_amount ?? prefill?.target_amount, null, maxBalance)
  const [dated, setDated] = useState(goal ? goal.target_date !== null : prefill ? prefill.target_date !== null : true)
  const [due, setDue] = useState(goal?.target_date ?? prefill?.target_date ?? monthRange(addMonths(monthOf(today), 6)).to)
  const [note, setNote] = useState(goal?.note ?? '')
  const [before] = useState(() => JSON.stringify([name, look.icon, look.color, target.text, dated, due, note]))
  const save = async () => {
    if (!name.trim()) return showToast({ kind: 'error', text: t('err.nameRequired') })
    if (!target.value) return showToast({ kind: 'error', text: t(target.problem) })
    const body = { name: name.trim(), icon: look.icon, color: look.color, target_amount: target.amount, target_date: dated ? due : null, note: note.trim() }
    if (await run(() => (goal ? api.patch(`/goals/${goal.id}`, body) : api.post('/goals', { id, ...body })), { done: t('goal.savedToast') })) onClose()
  }
  return (
    <Modal
      title={t(goal ? 'goal.edit' : 'goal.add')}
      width={460}
      onClose={onClose}
      onSubmit={save}
      dirty={before !== JSON.stringify([name, look.icon, look.color, target.text, dated, due, note])}
      footer={<><Button kind="soft" size="large" onClick={onClose}>{t('common.cancel')}</Button><Button type="submit" size="large" disabled={pending}>{t('common.save')}</Button></>}
    >
      <NameField look={look} label={t('goal.name')} value={name} onChange={setName} placeholder={t('goal.namePlaceholder')} />
      <AmountField label={t('goal.targetAmount')} state={target} />
      <div className="flex items-end gap-3">
        <div className="min-w-0 flex-1">
          {dated ? <DateField label={t('goal.deadlineField')} value={due} onChange={setDue} /> : <Field label={t('goal.deadlineField')}><span className="flex h-13 items-center rounded-[18px] bg-card px-4 text-base">{t('goal.noDeadline')}</span></Field>}
        </div>
        <span className="flex h-13 items-center"><Switch label={t('goal.deadlineField')} checked={dated} onChange={setDated} /></span>
      </div>
      <TextField label={t('common.note')} value={note} onChange={setNote} placeholder={t('common.optional')} />
      <LookFields form="goal" value={look} onChange={setLook} />
    </Modal>
  )
}

function EntryForm({ goal, direction, onClose }: { goal: Goal; direction: 'deposit' | 'withdraw'; onClose: () => void }) {
  const { t, today, money } = useLocale()
  const { run, pending } = useAction()
  const deposit = direction === 'deposit'
  const [id] = useState(newId)
  const amount = useAmount()
  const [date, setDate] = useState(today)
  const [note, setNote] = useState('')
  const save = async () => {
    if (!amount.value) return showToast({ kind: 'error', text: t(amount.problem) })
    const body = { id, direction, amount: amount.amount, occurred_on: date, note: note.trim() }
    if (await run(() => api.post(`/goals/${goal.id}/entries`, body), { done: t(deposit ? 'goal.deposited' : 'goal.withdrawn', { amount: money(amount.value) }) })) onClose()
  }
  const suggestion = deposit ? goal.monthly_needed : null
  return (
    <Modal
      title={t(deposit ? 'goal.deposit' : 'goal.withdrawLong')}
      width={460}
      onClose={onClose}
      onSubmit={save}
      dirty={amount.text !== ''}
      footer={<><Button kind="soft" size="large" onClick={onClose}>{t('common.cancel')}</Button><Button type="submit" size="large" disabled={pending}>{t(deposit ? 'goal.depositShort' : 'goal.withdraw')}</Button></>}
    >
      <AmountField label={t('common.amount')} state={amount} autoFocus placeholder={suggestion ? money(suggestion) : '0'} />
      <DateField label={t('common.date')} value={date} onChange={setDate} />
      <TextField label={t('common.note')} value={note} onChange={setNote} placeholder={t('common.optional')} />
    </Modal>
  )
}
