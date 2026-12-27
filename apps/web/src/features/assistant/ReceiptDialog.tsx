import { AlertTriangle, Plus, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { api } from '../../api/client.ts'
import type { ChatCard } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { useLocale } from '../../lib/locale.ts'
import { Button, IconButton } from '../../ui/controls.tsx'
import { Field, NearDateField, TextField } from '../../ui/fields.tsx'
import { Modal } from '../../ui/Modal.tsx'
import { CategoryField, useChoices, WalletField } from '../../ui/options.tsx'
import { showToast } from '../../ui/toast.ts'
import {
  applyFix,
  draftTotals,
  formatDecimal,
  isDraftDirty,
  parseAmount,
  suggestFix,
  toArguments,
  toDraft,
  type ReceiptDraft,
  type ReceiptFix,
  type ReceiptPayload,
} from './receipt.ts'

interface ReceiptDialogProps {
  actionId: string
  payload: ReceiptPayload
  photo?: string
  onClose: () => void
  onSaved: (outcome: { status: ChatCard['status']; undo_id?: string }) => void
}

/** Dialog for reviewing and editing a scanned receipt before saving it. */
export function ReceiptDialog({ actionId, payload, photo, onClose, onSaved }: ReceiptDialogProps) {
  const { t, money } = useLocale()
  const { wallets, categories } = useChoices()
  const { run, pending } = useAction()
  const initial = useMemo(() => toDraft(payload), [payload])
  const [draft, setDraft] = useState<ReceiptDraft>(initial)

  const totals = useMemo(() => draftTotals(draft), [draft])
  const fix = useMemo(() => suggestFix(totals), [totals])
  const dirty = useMemo(() => isDraftDirty(initial, draft), [initial, draft])

  const updateLine = (index: number, patch: Partial<ReceiptDraft['lines'][number]>) => {
    setDraft((prev) => ({
      ...prev,
      lines: prev.lines.map((line, i) => (i === index ? { ...line, ...patch } : line)),
    }))
  }

  const removeLine = (index: number) => {
    setDraft((prev) => ({ ...prev, lines: prev.lines.filter((_, i) => i !== index) }))
  }

  const addLine = () => {
    setDraft((prev) => ({
      ...prev,
      lines: [...prev.lines, { name: '', amount: '', category_id: null }],
    }))
  }

  const fixLabel = (item: ReceiptFix): string => {
    switch (item.kind) {
      case 'remove_fees':
        return t('receipt.fixFees')
      case 'remove_discount':
        return t('receipt.fixDiscount')
      case 'add_item':
        return t('receipt.fixAdd', { amount: money(formatDecimal(item.amount)) })
      case 'reduce_discount':
        return t('receipt.fixReduce', { amount: money(formatDecimal(item.amount)) })
    }
  }

  const valid =
    draft.lines.length > 0 &&
    draft.lines.every((line) => line.name.trim() !== '' && parseAmount(line.amount) > 0) &&
    totals.total > 0 &&
    Boolean(draft.wallet_id)

  const save = async () => {
    if (!valid) {
      showToast({ kind: 'error', text: t('err.amountRequired') })
      return
    }
    const result = await run(() =>
      api.post<{ status: ChatCard['status']; undo_id?: string }>(`/ai/actions/${actionId}/confirm`, {
        arguments: toArguments(draft),
      }),
    )
    if (!result) return
    onSaved(result)
  }

  return (
    <Modal
      title={t('receipt.edit')}
      width={photo ? 920 : 620}
      dirty={dirty}
      onClose={onClose}
      onSubmit={() => void save()}
      footer={
        <>
          <Button kind="soft" size="large" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" size="large" disabled={pending || !valid}>
            {t('receipt.save', { count: Math.max(1, totals.groupCount) })}
          </Button>
        </>
      }
    >
      <div className={photo ? 'grid gap-5 md:grid-cols-[300px_1fr]' : 'flex flex-col gap-4'}>
        {photo && (
          <div className="hidden overflow-hidden rounded-2xl bg-card md:block">
            <img src={photo} alt={t('receipt.photo')} className="max-h-[65dvh] w-full object-contain" />
          </div>
        )}
        <div className="flex min-w-0 flex-col gap-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <TextField
              label={t('receipt.shop')}
              value={draft.shop}
              onChange={(shop) => setDraft((prev) => ({ ...prev, shop }))}
              maxLength={100}
            />
            <WalletField
              value={draft.wallet_id}
              onChange={(wallet_id) => setDraft((prev) => ({ ...prev, wallet_id }))}
              wallets={wallets}
            />
          </div>

          <NearDateField
            value={draft.occurred_on}
            original={payload.occurred_on}
            onChange={(occurred_on) => setDraft((prev) => ({ ...prev, occurred_on }))}
          />

          {fix && (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-amber-300 bg-amber-50 px-3.5 py-2.5 text-sm">
              <span className="flex items-center gap-2 font-medium text-amber-900">
                <AlertTriangle aria-hidden="true" size={16} className="shrink-0 text-amber-600" />
                {fix.diff < 0
                  ? t('receipt.short', { amount: money(formatDecimal(Math.abs(fix.diff))) })
                  : t('receipt.over', { amount: money(formatDecimal(fix.diff)) })}
              </span>
              <Button
                kind="soft"
                onClick={() => setDraft((prev) => applyFix(prev, fix, t('receipt.itemName')))}
              >
                {fixLabel(fix)}
              </Button>
            </div>
          )}

          <div className="flex flex-col gap-2">
            <div className="flex items-center justify-between">
              <span className="text-sm font-medium text-muted">
                {t('receipt.itemName')} ({draft.lines.length})
              </span>
              <Button kind="plain" icon={Plus} onClick={addLine}>
                {t('receipt.addItem')}
              </Button>
            </div>
            <div className="flex flex-col gap-2.5">
              {draft.lines.map((line, index) => (
                <div
                  // oxlint-disable-next-line react/no-array-index-key -- receipt lines have no stable server id
                  key={index}
                  className="grid items-end gap-2 rounded-2xl bg-card p-3 sm:grid-cols-[1fr_120px_150px_auto]"
                >
                  <TextField
                    label={t('receipt.itemName')}
                    value={line.name}
                    onChange={(name) => updateLine(index, { name })}
                    maxLength={200}
                  />
                  <Field label={t('common.amount')}>
                    <input
                      type="text"
                      inputMode="decimal"
                      value={line.amount}
                      onChange={(event) => updateLine(index, { amount: event.target.value })}
                      className="h-13 w-full rounded-[18px] bg-white px-3.5 text-right font-medium outline-none focus-visible:outline-3 focus-visible:outline-brand"
                    />
                  </Field>
                  <CategoryField
                    value={line.category_id ?? ''}
                    onChange={(id) => updateLine(index, { category_id: id || null })}
                    kind={draft.kind}
                    categories={categories}
                  />
                  <IconButton
                    icon={Trash2}
                    label={t('common.delete')}
                    disabled={draft.lines.length <= 1}
                    onClick={() => removeLine(index)}
                  />
                </div>
              ))}
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <Field label={t('receipt.discount')}>
              <input
                type="text"
                inputMode="decimal"
                value={draft.discount}
                onChange={(event) => setDraft((prev) => ({ ...prev, discount: event.target.value }))}
                className="h-13 w-full rounded-[18px] bg-card px-4 text-right font-medium outline-none focus-visible:outline-3 focus-visible:outline-brand"
              />
            </Field>
            <Field label={t('receipt.fees')}>
              <input
                type="text"
                inputMode="decimal"
                value={draft.fees}
                onChange={(event) => setDraft((prev) => ({ ...prev, fees: event.target.value }))}
                className="h-13 w-full rounded-[18px] bg-card px-4 text-right font-medium outline-none focus-visible:outline-3 focus-visible:outline-brand"
              />
            </Field>
          </div>

          <div className="flex items-center justify-between border-t border-line pt-3">
            <span className="font-medium text-muted">{t('receipt.total')}</span>
            <span className="text-xl font-semibold">{money(formatDecimal(Math.max(0, totals.total)))}</span>
          </div>
        </div>
      </div>
    </Modal>
  )
}
