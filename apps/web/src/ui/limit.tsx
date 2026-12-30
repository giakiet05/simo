import { limitUse } from '../lib/limit.ts'
import { useLocale } from '../lib/locale.ts'

const bars = { ok: 'bg-limit', near: 'bg-near', over: 'bg-expense' }
const texts = { ok: 'text-muted', near: 'text-near-ink', over: 'text-loss-ink' }

const hiddenAmount = '••••••'

/** How much of a monthly limit is used: a bar over the words. Every screen shows a limit this way. */
export function LimitUse({ total, limit, large = false, hidden = false }: { total: string | number; limit: string | number; large?: boolean; hidden?: boolean }) {
  const { t, money, compact } = useLocale()
  const { percent, over, state } = limitUse(total, limit)
  const amount = hidden ? hiddenAmount : compact(limit)
  return (
    <span className={`flex flex-col ${large ? 'gap-1.5' : 'gap-0.5'}`}>
      <span className={`block overflow-hidden rounded-full ${large ? 'h-2.5 bg-track' : 'h-1 bg-rail'}`}>
        <span className={`block h-full rounded-full ${bars[state]}`} style={{ width: `${Math.min(100, percent)}%` }} />
      </span>
      <span className={`flex justify-between gap-2 ${large ? 'text-sm' : 'text-[12.5px]'} ${texts[state]}`}>
        <span>{over > 0 ? t('limit.over', { amount, over: hidden ? hiddenAmount : money(over) }) : t('limit.text', { amount })}</span>
        <span className="font-medium">{Math.round(percent)}%</span>
      </span>
    </span>
  )
}
