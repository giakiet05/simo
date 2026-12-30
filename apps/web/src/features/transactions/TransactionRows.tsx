import { ArrowRight } from 'lucide-react'
import { useState } from 'react'
import type { Transaction } from '../../api/types.ts'
import { kindClass } from '../../lib/color.ts'
import { monthOf } from '../../lib/dates.ts'
import { useLocale, type Locale } from '../../lib/locale.ts'
import { Glyph, Tile } from '../../ui/Glyph.tsx'
import { Row } from '../../ui/layout.tsx'
import { TransactionForm } from './TransactionForm.tsx'

/** How a transaction or transfer looks in every list. A transfer has no sign and no color. */
export function describeTransaction(item: Transaction, { t, flow, money }: Pick<Locale, 't' | 'flow' | 'money'>) {
  const moving = item.kind === 'transfer'
  const refunding = item.kind === 'refund'
  const category = item.category_name ?? t('common.uncategorized')
  const kind = moving ? t('common.transfer') : refunding ? `${t('common.refund')} · ${category}` : category
  return {
    icon: moving ? 'transfer' : item.category_icon,
    color: moving ? null : item.category_color,
    title: item.note || kind,
    kind,
    amount: moving ? money(item.amount) : flow(item.kind, item.amount),
    amountClass: kindClass(item.kind),
  }
}

/** The wallet of a transaction, or both wallets of a transfer. */
export function WalletNames({ item, size = 14 }: { item: Transaction; size?: number }) {
  return (
    <span className="flex min-w-0 flex-wrap items-center gap-x-1.5">
      <span className="flex min-w-0 items-center gap-1.5"><Glyph icon={item.wallet_icon} color={item.wallet_color} size={size} /><span className="truncate">{item.wallet_name}</span></span>
      {item.kind === 'transfer' && (
        <>
          <ArrowRight aria-hidden="true" size={size} className="shrink-0 text-muted" />
          <span className="flex min-w-0 items-center gap-1.5"><Glyph icon={item.to_wallet_icon} color={item.to_wallet_color} size={size} /><span className="truncate">{item.to_wallet_name}</span></span>
        </>
      )}
    </span>
  )
}

const hiddenAmount = '••••••'

/** A short list of transactions; clicking one opens it for editing. */
export function TransactionRows({ items, dates = true, wallets = true, hidden = false }: { items: Transaction[]; dates?: boolean; wallets?: boolean; hidden?: boolean }) {
  const locale = useLocale()
  const [editing, setEditing] = useState<Transaction | null>(null)
  return (
    <>
      {items.map((item) => {
        const { icon, color, title, amount, amountClass } = describeTransaction(item, locale)
        const refundTag = item.kind === 'refund' && item.effective_month && item.effective_month !== monthOf(item.occurred_on)
          ? locale.t('tx.refundFor', { month: locale.monthTick(item.effective_month) })
          : null
        return (
          <Row
            key={item.id}
            icon={<Tile icon={icon} color={color} />}
            title={title}
            long
            detail={<>{dates && <span>{locale.relative(item.occurred_on)}</span>}{refundTag && <span className="rounded bg-refund-soft px-1.5 py-0.5 text-[11px] font-medium text-refund-ink">{refundTag}</span>}{wallets && <WalletNames item={item} />}</>}
            amount={hidden ? hiddenAmount : amount}
            amountClass={hidden ? '' : amountClass}
            onClick={() => setEditing(item)}
          />
        )
      })}
      {editing && <TransactionForm transaction={editing} onClose={() => setEditing(null)} />}
    </>
  )
}
