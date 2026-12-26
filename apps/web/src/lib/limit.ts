/** How close spending is to the limit of its category. */
export type LimitState = 'ok' | 'near' | 'over'

/** The used part, in percent, from which a limit is shown as close. The server uses the same number. */
const near = 75

/** Compares spending with a monthly limit. */
export function limitUse(total: string | number, limit: string | number): { percent: number; over: number; state: LimitState } {
  const [spent, allowed] = [Number(total), Number(limit)]
  const percent = (spent / allowed) * 100
  return { percent, over: Math.max(0, spent - allowed), state: spent > allowed ? 'over' : percent >= near ? 'near' : 'ok' }
}
