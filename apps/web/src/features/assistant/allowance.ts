import type { ChatAllowance } from '../../api/types.ts'

/** What may still be asked today. */
export interface Allowance {
  /** Percent left, 0 only when nothing is. */
  left: number
  /** When it is full again. */
  resetsAt: Date
}

const day = 86_400_000

/** Reads the server's answer. One loaded before the last reset counts as full again. */
export function readAllowance(data: ChatAllowance | undefined, now = Date.now()): Allowance | null {
  if (!data) return null
  const resetsAt = Date.parse(data.resets_at)
  if (resetsAt > now) return { left: data.left_percent, resetsAt: new Date(resetsAt) }
  return { left: 100, resetsAt: new Date(resetsAt + (Math.floor((now - resetsAt) / day) + 1) * day) }
}

/** Splits the time until the reset, rounded up so the last minute does not read as zero. */
export function timeLeft(resetsAt: Date, now = Date.now()): { hours: number; minutes: number } {
  const minutes = Math.max(1, Math.ceil((resetsAt.getTime() - now) / 60_000))
  return { hours: Math.floor(minutes / 60), minutes: minutes % 60 }
}
