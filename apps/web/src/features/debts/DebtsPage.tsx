import { ArrowDown, ArrowUp, Plus } from 'lucide-react'
import { useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import { api } from '../../api/client.ts'
import { useDebtPerson, useDebts } from '../../api/queries.ts'
import type { DebtDirection, DebtEntry, DebtPerson } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { amountSize, personColor, signClass } from '../../lib/color.ts'
import { useLocale } from '../../lib/locale.ts'
import { newId } from '../../lib/uuid.ts'
import { Choice, Columns } from '../../ui/Columns.tsx'
import { ask } from '../../ui/confirm.ts'
import { Button, DeleteButton, EditButton, Hero, Segmented } from '../../ui/controls.tsx'
import { AmountField, DateField, TextField, useAmount } from '../../ui/fields.tsx'
import { Initial } from '../../ui/Glyph.tsx'
import { Card, Empty, Load, PageHeader, Panel, Row } from '../../ui/layout.tsx'
import { Modal } from '../../ui/Modal.tsx'
import { useChoices, WalletField } from '../../ui/options.tsx'
import { showToast } from '../../ui/toast.ts'

type Open = { form: 'person'; person?: DebtPerson } | { form: 'entry'; person: DebtPerson; direction: DebtDirection; entry?: DebtEntry } | null

/** People on the left, the money that went back and forth on the right. */
export function DebtsPage() {
  const { t, money } = useLocale()
  const navigate = useNavigate()
  const { id } = useParams()
  const debts = useDebts()
  const [open, setOpen] = useState<Open>(null)
  const close = () => setOpen(null)
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={t('nav.debts')}><Button icon={Plus} onClick={() => setOpen({ form: 'person' })}>{t('debt.addPerson')}</Button></PageHeader>
      <Load query={debts} heights={[112, 320]}>
        {(data) => {
          const selected = data.items.find((person) => person.id === id) ?? data.items[0]
          return (
            <>
              <Hero label={t('debt.owesMe')} value={money(data.owed_to_me)} side={[{ label: t('debt.iOwe'), value: money(data.owed_by_me) }]} />
              {selected ? (
                <Columns
                  list={
                    <Card className="p-1.5">
                      {data.items.map((person) => {
                        const balance = Number(person.balance)
                        return (
                          <Choice key={person.id} selected={person.id === selected.id} onClick={() => navigate(`/debts/${person.id}`)}>
                            <Initial name={person.name} color={personColor(person.name)} />
                            <span className="min-w-0 flex-1 leading-snug">
                              <span className="block truncate font-medium">{person.name}</span>
                              <span className="text-[13px] text-muted">{t(balance > 0 ? 'debt.owesMe' : balance < 0 ? 'debt.iOwe' : 'debt.settled')}</span>
                            </span>
                            {balance !== 0 && <span className={`font-semibold whitespace-nowrap ${amountSize(money(balance))} ${signClass(balance)}`}>{money(Math.abs(balance))}</span>}
                          </Choice>
                        )
                      })}
                    </Card>
                  }
                  detail={<PersonPanel key={selected.id} person={selected} onOpen={setOpen} />}
                />
              ) : (
                <Empty text={t('debt.none')} />
              )}
            </>
          )
        }}
      </Load>
      {open?.form === 'person' && <PersonForm person={open.person} onClose={close} onCreated={(personId) => navigate(`/debts/${personId}`)} />}
      {open?.form === 'entry' && <EntryForm person={open.person} entry={open.entry} initial={open.direction} onClose={close} />}
    </div>
  )
}

function PersonPanel({ person, onOpen }: { person: DebtPerson; onOpen: (open: Open) => void }) {
  const { t, money, date, signed } = useLocale()
  const navigate = useNavigate()
  const { run } = useAction()
  const detail = useDebtPerson(person.id)
  const balance = Number(person.balance)
  const { name } = person
  const remove = async () => {
    if (!(await ask({ title: t('debt.deletePersonAsk', { name }), text: t('debt.deletePersonText'), yes: t('common.delete') }))) return
    if (await run(() => api.delete(`/debt-people/${person.id}`), { done: t('debt.personDeleted', { name }) })) navigate('/debts')
  }
  return (
    <Panel>
      <div className="flex items-center gap-3">
        <Initial name={name} color={personColor(name)} />
        <h2 className="min-w-0 flex-1 truncate text-lg font-semibold">{name}</h2>
        <EditButton label={t('debt.rename')} onClick={() => onOpen({ form: 'person', person })} />
        <DeleteButton label={t('common.delete')} onClick={remove} />
      </div>
      <div className="mt-4 text-sm text-muted">{balance === 0 ? t('debt.settledWith', { name }) : t(balance > 0 ? 'debt.owesMe' : 'debt.iOwe')}</div>
      <div className={`text-[28px] leading-tight font-semibold tracking-tight ${signClass(balance)}`}>{money(Math.abs(balance))}</div>
      <div className="mt-4 flex gap-2.5 *:flex-1">
        <Button kind="soft" size="large" icon={ArrowDown} onClick={() => onOpen({ form: 'entry', person, direction: 'received' })}>{t('debt.received')}</Button>
        <Button size="large" icon={ArrowUp} onClick={() => onOpen({ form: 'entry', person, direction: 'gave' })}>{t('debt.gave')}</Button>
      </div>
      <h3 className="mt-5 mb-1 font-semibold">{t('common.history')}</h3>
      <Load query={detail} heights={[160]}>
        {({ entries }) =>
          entries.length === 0 ? <Empty text={t('common.empty')} /> : entries.map((entry) => {
            const gave = entry.direction === 'gave'
            const Icon = gave ? ArrowUp : ArrowDown
            return (
              <Row
                key={entry.id}
                icon={<span className={`flex size-10 items-center justify-center rounded-[14px] ${gave ? 'bg-soft text-brand' : 'bg-card'}`}><Icon aria-hidden="true" size={19} strokeWidth={2.2} /></span>}
                title={entry.note || t(gave ? 'debt.gave' : 'debt.received')}
                detail={[date(entry.occurred_on), entry.wallet_name].filter(Boolean).join(', ')}
                amount={signed(gave ? entry.amount : -Number(entry.amount))}
                amountClass={signClass(gave ? 1 : -1)}
                onClick={() => onOpen({ form: 'entry', person, direction: entry.direction, entry })}
              />
            )
          })
        }
      </Load>
    </Panel>
  )
}

function PersonForm({ person, onClose, onCreated }: { person?: DebtPerson; onClose: () => void; onCreated: (id: string) => void }) {
  const { t } = useLocale()
  const { run, pending } = useAction()
  const [id] = useState(newId)
  const [name, setName] = useState(person?.name ?? '')
  const save = async () => {
    const text = name.trim()
    if (!text) return showToast({ kind: 'error', text: t('err.nameRequired') })
    const saved = await run(() => (person ? api.patch(`/debt-people/${person.id}`, { name: text }) : api.post('/debt-people', { id, name: text })), { done: t('debt.personSaved', { name: text }) })
    if (!saved) return
    onClose()
    if (!person) onCreated(id)
  }
  return (
    <Modal
      title={t(person ? 'debt.rename' : 'debt.addPerson')}
      width={420}
      onClose={onClose}
      onSubmit={save}
      footer={<><Button kind="soft" size="large" onClick={onClose}>{t('common.cancel')}</Button><Button type="submit" size="large" disabled={pending}>{t('common.save')}</Button></>}
    >
      <TextField label={t('common.name')} value={name} onChange={setName} placeholder={t('debt.personPlaceholder')} maxLength={60} autoFocus />
    </Modal>
  )
}

function EntryForm({ person, entry, initial, onClose }: { person: DebtPerson; entry?: DebtEntry; initial: DebtDirection; onClose: () => void }) {
  const { t, today } = useLocale()
  const { run, pending } = useAction()
  const { wallets, defaultWallet } = useChoices()
  const [id] = useState(newId)
  const [direction, setDirection] = useState(initial)
  const amount = useAmount(entry?.amount)
  const [picked, setWallet] = useState<string | undefined>(entry ? (entry.wallet_id ?? '') : undefined)
  const [date, setDate] = useState(entry?.occurred_on ?? today)
  const [note, setNote] = useState(entry?.note ?? '')
  const walletId = picked ?? defaultWallet?.id ?? ''
  const save = async () => {
    if (!amount.value) return showToast({ kind: 'error', text: t(amount.problem) })
    const body = { direction, amount: amount.amount, wallet_id: walletId || null, occurred_on: date, note: note.trim() }
    if (await run(() => (entry ? api.patch(`/debt-entries/${entry.id}`, body) : api.post(`/debt-people/${person.id}/entries`, { id, ...body })), { done: t('debt.saved') })) onClose()
  }
  const remove = async () => {
    if (!entry || !(await ask({ title: t('debt.entryDeleteAsk'), yes: t('common.delete') }))) return
    if (await run(() => api.delete(`/debt-entries/${entry.id}`), { done: t('debt.entryDeleted') })) onClose()
  }
  return (
    <Modal
      title={entry ? person.name : t(direction === 'gave' ? 'debt.gave' : 'debt.received')}
      width={460}
      onClose={onClose}
      onSubmit={save}
      dirty={!entry && amount.text !== ''}
      footer={
        <>
          {entry && <Button kind="danger" size="large" className="flex-none!" disabled={pending} onClick={remove}>{t('common.delete')}</Button>}
          <Button kind="soft" size="large" onClick={onClose}>{t('common.cancel')}</Button>
          <Button type="submit" size="large" disabled={pending}>{t('common.save')}</Button>
        </>
      }
    >
      {entry && <Segmented label={t('tx.kind')} options={[{ value: 'received', label: t('debt.received') }, { value: 'gave', label: t('debt.gave') }]} value={direction} onChange={setDirection} />}
      <AmountField label={t('common.amount')} state={amount} autoFocus={!entry} />
      <div className="grid grid-cols-2 gap-3">
        <WalletField value={walletId} onChange={setWallet} wallets={wallets} empty={t('debt.noWallet')} />
        <DateField label={t('common.date')} value={date} onChange={setDate} />
      </div>
      <TextField label={t('common.content')} value={note} onChange={setNote} placeholder={t('common.optional')} />
    </Modal>
  )
}
