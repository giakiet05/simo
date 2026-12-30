import { useState } from 'react'
import { ApiError, api } from '../../api/client.ts'
import type { Kind, Transaction, Transfer } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { addMonths, monthOf } from '../../lib/dates.ts'
import { useLocale } from '../../lib/locale.ts'
import { newId } from '../../lib/uuid.ts'
import { ask } from '../../ui/confirm.ts'
import { Button, Segmented } from '../../ui/controls.tsx'
import { AmountField, NearDateField, TextField, useAmount } from '../../ui/fields.tsx'
import { Modal } from '../../ui/Modal.tsx'
import { CategoryField, useChoices, useKindOptions, WalletField } from '../../ui/options.tsx'
import { showToast } from '../../ui/toast.ts'

type FormKind = Kind | 'refund' | 'transfer'

/** Reads a transfer out of a line of the transaction list. */
function transferOf(item: Transaction): Transfer {
  return {
    id: item.id, amount: item.amount, note: item.note, occurred_on: item.occurred_on, created_at: item.created_at,
    from_wallet_id: item.wallet_id, from_wallet_name: item.wallet_name, to_wallet_id: item.to_wallet_id ?? '', to_wallet_name: item.to_wallet_name ?? '',
  }
}

interface TransactionFormProps {
  /** The transaction or transfer to edit; without one the form adds. */
  transaction?: Transaction
  transfer?: Transfer
  /** Opens the add form on the transfer tab, taking money from this wallet. */
  transferFrom?: string
  /** Opens the add form on the transfer tab, sending money to this wallet. */
  transferTo?: string
  /** Pre-fills the amount when opening a transfer from a shortfall notice. */
  transferAmount?: string
  /** What the add form has chosen already; all of it can still be changed. */
  preset?: { kind?: Kind; category_id?: string; wallet_id?: string }
  onClose: () => void
}

/**
 * Adds or edits spending, income or a transfer between two wallets. A transfer is stored
 * apart from the other two, so an existing one never changes into them or back.
 */
export function TransactionForm({ transaction, transfer: opened, transferFrom, transferTo, transferAmount, preset, onClose }: TransactionFormProps) {
  const { t, today, money, instant } = useLocale()
  const { run, pending } = useAction()
  const { wallets, categories, defaultWallet } = useChoices()
  const kinds = useKindOptions()
  const transfer = opened ?? (transaction?.kind === 'transfer' ? transferOf(transaction) : undefined)
  const existing = transfer ?? transaction
  const usualKind: Kind | 'refund' = transaction && transaction.kind !== 'transfer' ? transaction.kind : (preset?.kind ?? 'expense')
  const [id, setId] = useState(newId)
  const [kind, setKind] = useState<FormKind>(transfer || transferFrom !== undefined || transferTo !== undefined ? 'transfer' : usualKind)
  const moving = kind === 'transfer'
  const refunding = kind === 'refund'
  const amount = useAmount(existing?.amount ?? transferAmount, transfer ? null : transaction?.formula)
  const [categoryId, setCategoryId] = useState(transaction ? (transaction.category_id ?? '') : (preset?.category_id ?? ''))
  const [pickedWallet, setWallet] = useState(transfer?.from_wallet_id ?? transaction?.wallet_id ?? (transferFrom || preset?.wallet_id))
  const [pickedTarget, setTarget] = useState(transfer?.to_wallet_id ?? transferTo)
  const [date, setDate] = useState(existing?.occurred_on ?? today)
  const [effectiveMonth, setEffectiveMonth] = useState(transaction?.effective_month ?? monthOf(existing?.occurred_on ?? today))
  const [note, setNote] = useState(existing?.note ?? '')
  const fallbackSource = transferTo
    ? (defaultWallet && defaultWallet.id !== transferTo ? defaultWallet.id : wallets.find((wallet) => wallet.id !== transferTo)?.id ?? '')
    : (defaultWallet?.id ?? '')
  const walletId = pickedWallet ?? fallbackSource
  const targetId = pickedTarget ?? wallets.find((wallet) => wallet.id !== walletId)?.id ?? ''
  const [before] = useState(() => JSON.stringify([kind, amount.text, categoryId, pickedWallet, pickedTarget, date, effectiveMonth, note]))

  // A deleted wallet keeps its past transactions, so it must stay selectable here.
  const gone = [
    transfer && { id: transfer.from_wallet_id, name: transfer.from_wallet_name }, transfer && { id: transfer.to_wallet_id, name: transfer.to_wallet_name },
    transaction && !transfer && { id: transaction.wallet_id, name: transaction.wallet_name },
  ].filter((wallet) => wallet && !wallets.some((item) => item.id === wallet.id))
  const choices = [...wallets, ...(gone as typeof wallets)]
  const nameOf = (wallet: string) => choices.find((item) => item.id === wallet)?.name ?? ''
  const dirty = existing ? before !== JSON.stringify([kind, amount.text, categoryId, pickedWallet, pickedTarget, date, effectiveMonth, note]) : amount.text !== '' || note !== ''

  /** Stores a transfer; asks first when it would leave the source wallet below zero. */
  const move = async (allowNegative = false): Promise<boolean> => {
    const body = { from_wallet_id: walletId, to_wallet_id: targetId, amount: amount.amount, occurred_on: date, note: note.trim(), allow_negative: allowNegative }
    try {
      const saved = await run(
        () => (transfer ? api.patch<Transfer>(`/transfers/${transfer.id}`, body) : api.post<Transfer>('/transfers', { id, ...body })),
        {
          done: transfer ? t('transfer.updated') : t('transfer.done', { amount: money(amount.value ?? 0), name: nameOf(targetId) }),
          except: (error) => error.code === 'WALLET_WOULD_BE_NEGATIVE' && !allowNegative,
        },
      )
      return saved !== undefined
    } catch (error) {
      if (!(error instanceof ApiError)) throw error
      const anyway = await ask({ title: t('transfer.negativeAsk', { name: nameOf(walletId) }), text: t('transfer.negativeText'), yes: t('transfer.anyway'), no: t('common.cancel') })
      return anyway && move(true)
    }
  }
  const store = async (): Promise<boolean> => {
    if (moving) return move()
    const body = {
      kind, amount: amount.amount, formula: amount.formula, note: note.trim(), occurred_on: date,
      effective_month: refunding ? effectiveMonth : null,
      category_id: categoryId || null, wallet_id: walletId || null,
    }
    const saved = transaction
      ? await run(() => api.patch<Transaction>(`/transactions/${transaction.id}`, body), { done: t('tx.updated') })
      : await run(() => api.post<Transaction>('/transactions', { id, ...body }), { done: t('tx.saved', { amount: money(amount.value ?? 0) }) })
    return saved !== undefined
  }
  const save = async (another: boolean) => {
    if (!amount.value) return showToast({ kind: 'error', text: t(amount.problem) })
    if (moving && walletId === targetId) return showToast({ kind: 'error', text: t('err.SAME_WALLET') })
    if (!(await store())) return
    if (!another) return onClose()
    setId(newId())
    amount.setText('')
    setNote('')
  }
  const remove = async () => {
    if (!existing || !(await ask({ title: t(transfer ? 'transfer.deleteAsk' : 'tx.deleteAsk'), yes: t('common.delete') }))) return
    const path = transfer ? `/transfers/${transfer.id}` : `/transactions/${existing.id}`
    if (await run(() => api.delete(path), { done: t(transfer ? 'transfer.deleted' : 'tx.deleted') })) onClose()
  }
  const categoryKindOf = (value: FormKind): Kind => (value === 'income' ? 'income' : 'expense')
  const options: { value: FormKind; label: string }[] = [
    ...kinds,
    { value: 'refund', label: t('common.refund') },
    ...(existing || wallets.length < 2 ? [] : [{ value: 'transfer' as const, label: t('common.transfer') }]),
  ]
  const dateMonth = monthOf(date)
  const prevDateMonth = addMonths(dateMonth, -1)
  return (
    <Modal
      title={t(transfer ? 'transfer.edit' : existing ? 'tx.edit' : 'tx.add')}
      width={556}
      onClose={onClose}
      onSubmit={() => save(false)}
      dirty={dirty}
      footer={
        <>
          {existing ? (
            <Button kind="danger" size="large" onClick={remove} disabled={pending}>{t('common.delete')}</Button>
          ) : (
            <Button kind="soft" size="large" onClick={() => save(true)} disabled={pending}>{t('common.saveNext')}</Button>
          )}
          <Button type="submit" size="large" disabled={pending}>{t('common.save')}</Button>
        </>
      }
    >
      {!transfer && (
        <Segmented
          label={t('tx.kind')}
          options={options}
          value={kind}
          onChange={(next) => {
            if (categoryKindOf(next) !== categoryKindOf(kind)) {
              setCategoryId(next === usualKind ? (preset?.category_id ?? '') : '')
            }
            setKind(next)
          }}
        />
      )}
      <AmountField label={t('common.amount')} state={amount} large autoFocus={!existing} />
      <div className="grid gap-x-3 gap-y-4 sm:grid-cols-2">
        {moving ? (
          <>
            <WalletField label={t('common.from')} value={walletId} onChange={(next) => { if (next === targetId) setTarget(walletId); setWallet(next) }} wallets={choices} />
            <WalletField label={t('common.to')} value={targetId} onChange={(next) => { if (next === walletId) setWallet(targetId); setTarget(next) }} wallets={choices} />
          </>
        ) : (
          <>
            <CategoryField value={categoryId} onChange={setCategoryId} kind={categoryKindOf(kind)} categories={categories} />
            <WalletField value={walletId} onChange={setWallet} wallets={choices} />
          </>
        )}
      </div>
      <TextField label={t('common.content')} value={note} onChange={setNote} placeholder={t(moving ? 'transfer.notePlaceholder' : 'common.optional')} />
      <NearDateField
        value={date}
        onChange={(next) => {
          if (effectiveMonth === monthOf(date)) setEffectiveMonth(monthOf(next))
          setDate(next)
        }}
        original={existing?.occurred_on}
      />
      {refunding && (
        <div className="flex flex-col gap-1.5">
          <span className="text-sm font-medium text-muted">{t('tx.refundMonth')}</span>
          <div className="flex flex-wrap items-center gap-2">
            {([
              [dateMonth, t('tx.thisMonth')],
              [prevDateMonth, t('tx.lastMonth')],
            ] as const).map(([value, label]) => (
              <button
                key={value}
                type="button"
                aria-pressed={effectiveMonth === value}
                onClick={() => setEffectiveMonth(value)}
                className={`min-h-10 rounded-xl px-3 text-sm font-medium ${effectiveMonth === value ? 'bg-soft text-brand' : 'bg-card hover:bg-soft'}`}
              >
                {label}
              </button>
            ))}
            <input
              type="month"
              aria-label={t('tx.refundMonth')}
              value={effectiveMonth}
              onChange={(event) => { if (event.target.value) setEffectiveMonth(event.target.value) }}
              className="min-h-10 rounded-xl bg-card px-3 text-sm font-medium outline-none focus-visible:outline-3 focus-visible:outline-brand"
            />
          </div>
        </div>
      )}
      {existing?.created_at && <p className="text-[13px] text-muted">{t('tx.createdAt', { time: instant(existing.created_at) })}</p>}
    </Modal>
  )
}
