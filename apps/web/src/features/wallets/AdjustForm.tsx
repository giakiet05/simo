import { useState } from 'react'
import { api } from '../../api/client.ts'
import type { Wallet } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { signClass } from '../../lib/color.ts'
import { maxBalance } from '../../lib/formula.ts'
import { useLocale } from '../../lib/locale.ts'
import { newId } from '../../lib/uuid.ts'
import { Button } from '../../ui/controls.tsx'
import { AmountField, DateField, TextField, useAmount } from '../../ui/fields.tsx'
import { Card } from '../../ui/layout.tsx'
import { Modal } from '../../ui/Modal.tsx'
import { showToast } from '../../ui/toast.ts'

/** Sets the real balance of a wallet; the difference is recorded, not counted as spending. */
export function AdjustForm({ wallet, onClose }: { wallet: Wallet; onClose: () => void }) {
  const { t, today, money, signed } = useLocale()
  const { run, pending } = useAction()
  const [id] = useState(newId)
  const actual = useAmount(null, null, maxBalance)
  const [date, setDate] = useState(today)
  const [note, setNote] = useState('')
  const delta = actual.value === null ? null : actual.value - Number(wallet.balance)
  const save = async () => {
    if (actual.value === null) return showToast({ kind: 'error', text: t(actual.problem) })
    // expected_balance makes the server refuse when another device changed the wallet meanwhile.
    const body = { id, wallet_id: wallet.id, actual_balance: actual.amount, expected_balance: wallet.balance, occurred_on: date, note: note.trim() }
    if (await run(() => api.post('/wallet-adjustments', body), { done: t('adjust.done') })) onClose()
  }
  const facts = [
    [t('common.wallet'), wallet.name, ''],
    [t('adjust.inApp'), money(wallet.balance), ''],
    [t('adjust.delta'), delta === null ? '–' : signed(delta), signClass(delta ?? 0)],
  ]
  return (
    <Modal
      title={t('adjust.title')}
      width={460}
      onClose={onClose}
      onSubmit={save}
      dirty={actual.text !== ''}
      footer={
        <>
          <Button kind="soft" size="large" onClick={onClose}>{t('common.cancel')}</Button>
          <Button type="submit" size="large" disabled={pending || delta === 0}>
            {delta ? t(delta > 0 ? 'adjust.up' : 'adjust.down', { amount: money(Math.abs(delta)) }) : t('common.save')}
          </Button>
        </>
      }
    >
      <AmountField label={t('adjust.actual')} state={actual} autoFocus />
      <Card className="px-4 py-1">
        {facts.map(([label, value, color]) => (
          <div key={label} className="flex min-h-11 items-center justify-between gap-4"><span className="text-muted">{label}</span><span className={`font-semibold ${color}`}>{value}</span></div>
        ))}
      </Card>
      <div className="grid grid-cols-2 gap-3">
        <DateField label={t('common.date')} value={date} onChange={setDate} />
        <TextField label={t('common.note')} value={note} onChange={setNote} placeholder={t('adjust.notePlaceholder')} />
      </div>
    </Modal>
  )
}
