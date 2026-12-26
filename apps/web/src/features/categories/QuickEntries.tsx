import { Plus, X } from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useLocation } from 'react-router'
import { api } from '../../api/client.ts'
import { useQuickEntries } from '../../api/queries.ts'
import type { QuickEntry } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { useLocale } from '../../lib/locale.ts'
import { newId } from '../../lib/uuid.ts'
import { Button, IconButton } from '../../ui/controls.tsx'
import { AmountField, TextField, useAmount } from '../../ui/fields.tsx'
import { Tile } from '../../ui/Glyph.tsx'
import { Card, Empty, Load, Row, Section } from '../../ui/layout.tsx'
import { Modal } from '../../ui/Modal.tsx'
import { CategoryField, useChoices, WalletField } from '../../ui/options.tsx'
import { showToast } from '../../ui/toast.ts'

const maxPins = 5

/** The entries behind the quick buttons: which ones the overview shows, and what they record. */
export function QuickEntries() {
  const { t, money } = useLocale()
  const { hash } = useLocation()
  const ref = useRef<HTMLDivElement>(null)
  const { run, pending } = useAction()
  const quick = useQuickEntries()
  const [form, setForm] = useState<{ entry?: QuickEntry } | null>(null)
  const pin = (entries: QuickEntry[]) => run(() => api.put('/quick-entries/pins', { ids: entries.map((entry) => entry.id) }))
  const loaded = quick.data !== undefined
  // The overview links here with #quick.
  useEffect(() => {
    if (loaded && hash === '#quick') ref.current?.scrollIntoView({ block: 'center' })
  }, [loaded, hash])
  return (
    <div ref={ref}>
    <Section title={t('settings.quick')} action={<IconButton icon={Plus} label={t('settings.quickAdd')} className="text-brand" onClick={() => setForm({})} />}>
      <Load query={quick} heights={[180]}>
        {({ items }) => {
          const pinned = items.filter((entry) => entry.pin_position !== null).toSorted((a, b) => Number(a.pin_position) - Number(b.pin_position))
          const others = items.filter((entry) => entry.pin_position === null)
          const row = (entry: QuickEntry, button: ReactNode) => (
            <Row key={entry.id} icon={<Tile icon={entry.category_icon} color={entry.category_color} size={38} />} title={entry.name} detail={entry.wallet_name} amount={money(entry.amount)} onClick={() => setForm({ entry })}>{button}</Row>
          )
          if (items.length === 0) return <Card><Empty text={t('common.empty')} /></Card>
          return (
            <Card className="px-5 py-3">
              <div className="flex justify-between text-sm text-muted"><span>{t('settings.quickOn')}</span><span>{pinned.length}/{maxPins}</span></div>
              {pinned.map((entry) => row(entry, <IconButton icon={X} size={18} label={t('settings.quickUnpin', { name: entry.name })} disabled={pending} onClick={() => pin(pinned.filter((item) => item !== entry))} />))}
              {others.length > 0 && <div className="mt-3 text-sm text-muted">{t('settings.quickOther')}</div>}
              {others.map((entry) =>
                row(entry, (
                  <IconButton
                    icon={Plus} size={18} label={t('settings.quickPin', { name: entry.name })} disabled={pending} className="text-brand"
                    onClick={() => (pinned.length < maxPins ? pin([...pinned, entry]) : showToast({ kind: 'error', text: t('settings.quickFull') }))}
                  />
                )),
              )}
            </Card>
          )
        }}
      </Load>
      {form && <QuickForm entry={form.entry} onClose={() => setForm(null)} />}
    </Section>
    </div>
  )
}

/** Adds or edits one quick entry. */
function QuickForm({ entry, onClose }: { entry?: QuickEntry; onClose: () => void }) {
  const { t } = useLocale()
  const { run, pending } = useAction()
  const { wallets, categories, defaultWallet } = useChoices()
  const [id] = useState(newId)
  const [name, setName] = useState(entry?.name ?? '')
  const amount = useAmount(entry?.amount)
  const [categoryId, setCategoryId] = useState(entry?.category_id ?? '')
  const [picked, setPicked] = useState(entry?.wallet_id)
  const walletId = picked ?? defaultWallet?.id ?? ''
  const save = async () => {
    if (!name.trim()) return showToast({ kind: 'error', text: t('err.nameRequired') })
    if (!amount.value) return showToast({ kind: 'error', text: t(amount.problem) })
    const body = { name: name.trim(), amount: amount.amount, category_id: categoryId || null, wallet_id: walletId || null }
    if (await run(() => (entry ? api.patch(`/quick-entries/${entry.id}`, body) : api.post('/quick-entries', { id, ...body })), { done: t('settings.quickSaved') })) onClose()
  }
  const remove = async () => {
    if (entry && (await run(() => api.delete(`/quick-entries/${entry.id}`), { done: t('settings.quickDeleted') }))) onClose()
  }
  return (
    <Modal
      title={t(entry ? 'settings.quickEdit' : 'settings.quickAdd')}
      width={460}
      onClose={onClose}
      onSubmit={save}
      footer={<>{entry ? <Button kind="danger" size="large" disabled={pending} onClick={remove}>{t('common.delete')}</Button> : <Button kind="soft" size="large" onClick={onClose}>{t('common.cancel')}</Button>}<Button type="submit" size="large" disabled={pending}>{t('common.save')}</Button></>}
    >
      <TextField label={t('common.name')} value={name} onChange={setName} maxLength={60} />
      <AmountField label={t('common.amount')} state={amount} />
      <div className="grid grid-cols-2 gap-3">
        <CategoryField value={categoryId} onChange={setCategoryId} kind="expense" categories={categories} />
        <WalletField value={walletId} onChange={setPicked} wallets={wallets} />
      </div>
    </Modal>
  )
}
