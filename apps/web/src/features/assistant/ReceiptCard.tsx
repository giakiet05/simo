import { AlertTriangle, Check, HelpCircle, Pencil, Undo2, X } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { api, query } from '../../api/client.ts'
import type { ChatCard } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { kindClass } from '../../lib/color.ts'
import { useLocale, type TextKey } from '../../lib/locale.ts'
import { Button, IconButton } from '../../ui/controls.tsx'
import { Tile } from '../../ui/Glyph.tsx'
import { showToast } from '../../ui/toast.ts'
import { ReceiptDialog } from './ReceiptDialog.tsx'
import { draftTotals, formatDecimal, parseAmount, suggestFix, toDraft, type ReceiptPayload } from './receipt.ts'

interface ReceiptCardProps {
  card: ChatCard
  photo?: string
}

/** Renders a scanned receipt proposal with category groups, warnings, edit dialog, and save/skip actions. */
export function ReceiptCard({ card, photo }: ReceiptCardProps) {
  const { t, money, relative } = useLocale()
  const navigate = useNavigate()
  const { run, pending } = useAction()
  const [outcome, setOutcome] = useState<{ status: ChatCard['status']; undoId?: string } | null>(null)
  const [undone, setUndone] = useState(false)
  const [editing, setEditing] = useState(false)

  const payload = card.payload as ReceiptPayload
  const status = undone ? 'undone' : (outcome?.status ?? card.status)
  const undoId = outcome?.undoId ?? card.undo_id ?? undefined

  const totals = draftTotals(toDraft(payload))
  const fix = suggestFix(totals)
  const nonZeroGroups = payload.groups.filter((g) => parseAmount(g.amount) > 0).length
  const saveCount = Math.max(1, nonZeroGroups)

  const finishSave = (result: { status: ChatCard['status']; undo_id?: string }) => {
    setOutcome({ status: result.status, undoId: result.undo_id })
    setEditing(false)
    if (result.undo_id) {
      const id = result.undo_id
      showToast({
        kind: 'ok',
        text: t('ai.saved'),
        action: {
          label: t('common.undo'),
          run: () => void run(() => api.post(`/undo/${id}`)).then((ok) => { if (ok) setUndone(true) }),
        },
      })
    }
  }

  const saveDirect = async () => {
    if (!card.action_id) return
    const result = await run(() =>
      api.post<{ status: ChatCard['status']; undo_id?: string }>(`/ai/actions/${card.action_id}/confirm`, {}),
    )
    if (result) finishSave(result)
  }

  const skip = async () => {
    if (!card.action_id) return
    const result = await run(() =>
      api.post<{ status: ChatCard['status'] }>(`/ai/actions/${card.action_id}/cancel`),
    )
    if (result) setOutcome({ status: result.status })
  }

  const undo = async () => {
    if (!undoId) return
    if (await run(() => api.post(`/undo/${undoId}`))) setUndone(true)
  }

  const viewDuplicate = () => {
    if (!payload.duplicate) return
    navigate(
      `/transactions${query({
        from: payload.duplicate.occurred_on,
        to: payload.duplicate.occurred_on,
        kind: payload.kind,
      })}`,
    )
  }

  const discountAmount = parseAmount(payload.discount)

  return (
    <div className="w-full max-w-110 rounded-3xl border border-line px-4 pt-3.5 pb-3">
      <div className="mb-2.5 flex items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="truncate font-semibold">{payload.shop || t('receipt.photo')}</div>
          <div className="text-sm text-muted">
            {relative(payload.occurred_on)} · {payload.wallet.name}
          </div>
        </div>
        <div className={`shrink-0 text-right text-lg font-semibold ${kindClass(payload.kind)}`}>
          {money(payload.total)}
        </div>
      </div>

      {status === 'pending' && fix && (
        <div className="mb-2.5 flex items-center justify-between gap-2 rounded-2xl border border-amber-300 bg-amber-50 px-3 py-2 text-xs font-medium text-amber-900">
          <span className="flex items-center gap-1.5">
            <AlertTriangle aria-hidden="true" size={14} className="shrink-0 text-amber-600" />
            {fix.diff < 0
              ? t('receipt.short', { amount: money(formatDecimal(Math.abs(fix.diff))) })
              : t('receipt.over', { amount: money(formatDecimal(fix.diff)) })}
          </span>
          <button
            type="button"
            onClick={() => setEditing(true)}
            className="shrink-0 font-semibold text-amber-900 underline underline-offset-2"
          >
            {t('common.edit')}
          </button>
        </div>
      )}

      {status === 'pending' && payload.duplicate && (
        <div className="mb-2.5 flex items-center justify-between gap-2 rounded-2xl border border-amber-300 bg-amber-50 px-3 py-2 text-xs font-medium text-amber-900">
          <span className="flex items-center gap-1.5">
            <AlertTriangle aria-hidden="true" size={14} className="shrink-0 text-amber-600" />
            {t('receipt.duplicate', {
              amount: money(payload.duplicate.amount),
              date: relative(payload.duplicate.occurred_on),
            })}
          </span>
          <button
            type="button"
            onClick={viewDuplicate}
            className="shrink-0 font-semibold text-amber-900 underline underline-offset-2"
          >
            {t('common.view')}
          </button>
        </div>
      )}

      <div className="flex flex-col gap-1.5">
        {payload.groups.map((group, index) => {
          const uncategorized = group.category === null
          return (
            <div
              key={group.category?.id ?? `uncat-${index}`}
              className={`flex items-center gap-3 rounded-2xl px-2.5 py-2 ${
                uncategorized ? 'border border-amber-400 bg-amber-50/40' : 'bg-card/60'
              }`}
            >
              {group.category ? (
                <Tile icon={group.category.icon} color={group.category.color} size={36} />
              ) : (
                <span className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-amber-100 text-amber-700">
                  <HelpCircle aria-hidden="true" size={18} />
                </span>
              )}
              <div className="min-w-0 flex-1">
                <div className="truncate text-sm font-medium">
                  {group.category ? group.category.name : t('common.uncategorized')}
                </div>
                <div className="truncate text-xs text-muted">{group.names.join(', ')}</div>
              </div>
              <div className="shrink-0 text-right text-sm font-semibold">{money(group.amount)}</div>
            </div>
          )
        })}
      </div>

      {discountAmount > 0 && (
        <p className="mt-2 text-xs text-muted">{t('receipt.afterDiscount', { amount: money(payload.discount) })}</p>
      )}

      {status === 'pending' ? (
        <div className="mt-3 mb-0.5 flex items-center gap-2">
          <Button size="large" className="flex-1" disabled={pending} onClick={() => void saveDirect()}>
            {t('receipt.save', { count: saveCount })}
          </Button>
          <Button kind="soft" size="large" icon={Pencil} disabled={pending} onClick={() => setEditing(true)}>
            {t('common.edit')}
          </Button>
          <IconButton icon={X} label={t('ai.skip')} disabled={pending} onClick={() => void skip()} />
        </div>
      ) : (
        <SettledFooter status={status} undoId={undoId} pending={pending} onUndo={() => void undo()} />
      )}

      {editing && card.action_id && (
        <ReceiptDialog
          actionId={card.action_id}
          payload={payload}
          photo={photo}
          onClose={() => setEditing(false)}
          onSaved={finishSave}
        />
      )}
    </div>
  )
}

function SettledFooter({
  status,
  undoId,
  pending,
  onUndo,
}: {
  status: ChatCard['status']
  undoId?: string
  pending: boolean
  onUndo: () => void
}) {
  const { t } = useLocale()
  const text: TextKey =
    status === 'done' ? 'ai.saved' : status === 'undone' ? 'ai.undone' : status === 'cancelled' ? 'ai.kept' : 'ai.expired'
  const Icon = status === 'done' ? Check : status === 'undone' ? Undo2 : X
  return (
    <div className="mt-2 flex min-h-11 items-center justify-between gap-3 border-t border-line pt-1 text-sm font-medium">
      <span className={`flex items-center gap-2 ${status === 'done' ? 'text-brand' : 'text-muted'}`}>
        <Icon aria-hidden="true" size={17} strokeWidth={2.4} />
        {t(text)}
      </span>
      {status === 'done' && undoId && (
        <button type="button" disabled={pending} onClick={onUndo} className="min-h-11 px-1 font-semibold text-brand">
          {t('common.undo')}
        </button>
      )}
    </div>
  )
}
