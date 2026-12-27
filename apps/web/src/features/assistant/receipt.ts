import type { Kind } from '../../api/types.ts'

/** Display reference to a wallet or category inside a receipt card. */
export interface ReceiptRef {
  id: string
  name: string
  icon: string
  color: string
}

/** Single line item on a receipt card. */
export interface ReceiptLine {
  name: string
  amount: string
  category_id: string | null
}

/** Category group computed by the server for a receipt card. */
export interface ReceiptGroup {
  category: ReceiptRef | null
  names: string[]
  gross: string
  amount: string
}

/** Duplicate warning attached to a receipt card. */
export interface ReceiptDuplicate {
  occurred_on: string
  amount: string
  transaction_ids: string[]
}

/** Payload of a receipt card returned by the server. */
export interface ReceiptPayload {
  shop: string
  kind: Kind
  occurred_on: string
  wallet: ReceiptRef
  lines: ReceiptLine[]
  groups: ReceiptGroup[]
  discount: string
  fees: string
  total: string
  printed_total: string | null
  duplicate: ReceiptDuplicate | null
}

/** Editable receipt state used in the edit dialog. */
export interface ReceiptDraft {
  shop: string
  kind: Kind
  occurred_on: string
  wallet_id: string
  lines: ReceiptLine[]
  discount: string
  fees: string
  printed_total: string | null
}

/** Body sent inside `{ arguments }` to POST /ai/actions/{id}/confirm. */
export interface ReceiptEditArguments {
  shop: string
  kind: Kind
  occurred_on: string
  wallet_id: string
  lines: ReceiptLine[]
  discount: string
  fees: string
  printed_total: string | null
}

/** Suggested action to reconcile a mismatch with the printed total. */
export type ReceiptFix =
  | { kind: 'remove_fees'; diff: number }
  | { kind: 'remove_discount'; diff: number }
  | { kind: 'add_item'; amount: number; diff: number }
  | { kind: 'reduce_discount'; amount: number; diff: number }

/** Summary numbers derived from a receipt draft. */
export interface ReceiptTotals {
  gross: number
  discount: number
  fees: number
  total: number
  printedTotal: number | null
  groupCount: number
}

/** Parses a plain decimal string into a finite non-negative number. */
export function parseAmount(value: string | null | undefined): number {
  if (!value) return 0
  const parsed = Number(value)
  return Number.isFinite(parsed) && parsed > 0 ? parsed : 0
}

/** Formats a number to at most 2 decimal places without trailing zeros. */
export function formatDecimal(value: number): string {
  const rounded = Math.round(value * 100) / 100
  return Number.isInteger(rounded) ? String(rounded) : rounded.toFixed(2).replace(/\.?0+$/, '')
}

/** Converts a receipt card payload into an editable draft. */
export function toDraft(payload: ReceiptPayload): ReceiptDraft {
  return {
    shop: payload.shop,
    kind: payload.kind,
    occurred_on: payload.occurred_on,
    wallet_id: payload.wallet.id,
    lines: payload.lines.map((line) => ({ ...line })),
    discount: payload.discount,
    fees: payload.fees,
    printed_total: payload.printed_total,
  }
}

/** Converts an editable draft into the API confirm arguments shape. */
export function toArguments(draft: ReceiptDraft): ReceiptEditArguments {
  return {
    shop: draft.shop.trim(),
    kind: draft.kind,
    occurred_on: draft.occurred_on,
    wallet_id: draft.wallet_id,
    lines: draft.lines.map((line) => ({
      name: line.name.trim(),
      amount: formatDecimal(parseAmount(line.amount)),
      category_id: line.category_id || null,
    })),
    discount: formatDecimal(parseAmount(draft.discount)),
    fees: formatDecimal(parseAmount(draft.fees)),
    printed_total: draft.printed_total,
  }
}

/** Computes live totals and distinct category group count for a draft. */
export function draftTotals(draft: ReceiptDraft): ReceiptTotals {
  let gross = 0
  const categories = new Set<string>()
  for (const line of draft.lines) {
    const amount = parseAmount(line.amount)
    if (amount > 0) {
      gross += amount
      categories.add(line.category_id ?? '__uncategorized__')
    }
  }
  const discount = parseAmount(draft.discount)
  const fees = parseAmount(draft.fees)
  const total = Math.round((gross + fees - discount) * 100) / 100
  const printedTotal = draft.printed_total !== null && draft.printed_total !== '' ? parseAmount(draft.printed_total) : null
  return { gross: Math.round(gross * 100) / 100, discount, fees, total, printedTotal, groupCount: categories.size }
}

const epsilon = 0.005

/**
 * Evaluates mismatch rules in spec order (section 4) and returns the first
 * applicable fix suggestion, or null when totals match or printedTotal is absent.
 */
export function suggestFix(totals: Pick<ReceiptTotals, 'gross' | 'discount' | 'fees' | 'total' | 'printedTotal'>): ReceiptFix | null {
  const { gross, discount, fees, total, printedTotal } = totals
  if (printedTotal === null) return null
  const diff = Math.round((total - printedTotal) * 100) / 100
  if (Math.abs(diff) < epsilon) return null
  if (fees > 0 && Math.abs(gross - discount - printedTotal) < epsilon) {
    return { kind: 'remove_fees', diff }
  }
  if (discount > 0 && Math.abs(gross + fees - printedTotal) < epsilon) {
    return { kind: 'remove_discount', diff }
  }
  if (printedTotal > total) {
    return { kind: 'add_item', amount: Math.round((printedTotal - total) * 100) / 100, diff }
  }
  return { kind: 'reduce_discount', amount: Math.round((total - printedTotal) * 100) / 100, diff }
}

/** Applies a suggested mismatch fix to a receipt draft without mutating it. */
export function applyFix(draft: ReceiptDraft, fix: ReceiptFix, defaultItemName: string): ReceiptDraft {
  switch (fix.kind) {
    case 'remove_fees':
      return { ...draft, fees: '0' }
    case 'remove_discount':
      return { ...draft, discount: '0' }
    case 'add_item':
      return {
        ...draft,
        lines: [...draft.lines, { name: defaultItemName, amount: formatDecimal(fix.amount), category_id: null }],
      }
    case 'reduce_discount':
      return {
        ...draft,
        discount: formatDecimal(parseAmount(draft.discount) + fix.amount),
      }
  }
}

/** Reports whether the user has modified any field in the receipt draft. */
export function isDraftDirty(initial: ReceiptDraft, current: ReceiptDraft): boolean {
  return JSON.stringify(initial) !== JSON.stringify(current)
}
