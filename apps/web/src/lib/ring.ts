/** One part of a ring. The key tells parts apart, because names can repeat. */
export interface RingPart {
  key: string
  name: string
  color: string | null
  total: number
}

/** Parts below this share are joined into one. */
const smallest = 0.04

/** Returns the parts of a ring, largest first, with the small ones apart so they can be joined. */
export function ringParts(items: RingPart[]): { parts: RingPart[]; small: RingPart[] } {
  const sorted = items.filter((item) => item.total > 0).toSorted((a, b) => b.total - a.total)
  const whole = sorted.reduce((sum, item) => sum + item.total, 0)
  const small = sorted.filter((item) => item.total < whole * smallest)
  // Joining a single part would only hide its name.
  return small.length < 2 ? { parts: sorted, small: [] } : { parts: sorted.slice(0, sorted.length - small.length), small }
}
