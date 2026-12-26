import { useState } from 'react'
import { api } from '../../api/client.ts'
import type { Look, Wallet } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { maxBalance } from '../../lib/formula.ts'
import { useLocale } from '../../lib/locale.ts'
import { newId } from '../../lib/uuid.ts'
import { Button, SwitchRow } from '../../ui/controls.tsx'
import { AmountField, useAmount } from '../../ui/fields.tsx'
import { LookFields, NameField } from '../../ui/LookField.tsx'
import { Modal } from '../../ui/Modal.tsx'
import { showToast } from '../../ui/toast.ts'

/** Adds or edits a wallet. starter fills in a cash wallet for a new account. */
export function WalletForm({ wallet, starter, onClose }: { wallet?: Wallet; starter?: boolean; onClose: () => void }) {
  const { t, language } = useLocale()
  const { run, pending } = useAction()
  const [id] = useState(newId)
  const [name, setName] = useState(wallet?.name ?? (starter ? (language === 'vi' ? 'Tiền mặt' : 'Cash') : ''))
  const [look, setLook] = useState<Look>(wallet ?? (starter ? { icon: 'money', color: '#1F9254' } : { icon: 'wallet', color: '#2469D6' }))
  const initial = useAmount(wallet?.initial_balance, null, maxBalance)
  const [isDefault, setDefault] = useState(wallet?.is_default ?? false)
  const [excluded, setExcluded] = useState(wallet?.exclude_from_total ?? false)
  const [before] = useState(() => JSON.stringify([name, look.icon, look.color, initial.text, isDefault, excluded]))
  const save = async () => {
    if (!name.trim()) return showToast({ kind: 'error', text: t('err.nameRequired') })
    if (initial.text && initial.value === null) return showToast({ kind: 'error', text: t(initial.problem) })
    const body = { name: name.trim(), icon: look.icon, color: look.color, initial_balance: initial.amount ?? '0', is_default: isDefault, exclude_from_total: excluded }
    const saved = await run(() => (wallet ? api.patch(`/wallets/${wallet.id}`, body) : api.post('/wallets', { id, ...body })), { done: t('wallet.saved') })
    if (saved) onClose()
  }
  return (
    <Modal
      title={t(wallet ? 'wallet.edit' : 'wallet.add')}
      width={460}
      onClose={onClose}
      onSubmit={save}
      dirty={before !== JSON.stringify([name, look.icon, look.color, initial.text, isDefault, excluded])}
      footer={<><Button kind="soft" size="large" onClick={onClose}>{t('common.cancel')}</Button><Button type="submit" size="large" disabled={pending}>{t('common.save')}</Button></>}
    >
      <NameField look={look} label={t('wallet.name')} value={name} onChange={setName} placeholder={t('wallet.namePlaceholder')} />
      <AmountField label={t('wallet.initial')} state={initial} />
      <LookFields form="wallet" value={look} onChange={setLook} />
      {/* A default wallet stays the default until another one takes over. */}
      <SwitchRow label={t('wallet.setDefault')} checked={isDefault} onChange={setDefault} disabled={wallet?.is_default} />
      <SwitchRow label={t('wallet.exclude')} checked={excluded} onChange={setExcluded} />
    </Modal>
  )
}
