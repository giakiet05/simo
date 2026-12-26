/** Returns the ids with one of them moved to index, kept inside the list. */
export function moved(ids: string[], id: string, index: number): string[] {
  const rest = ids.filter((item) => item !== id)
  return rest.toSpliced(Math.max(0, Math.min(rest.length, index)), 0, id)
}
