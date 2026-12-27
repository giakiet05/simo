import { describe, expect, test } from 'vitest'
import { stripDataUrl } from './photo.ts'
import { applyFix, draftTotals, isDraftDirty, suggestFix, toArguments, type ReceiptDraft } from './receipt.ts'

const baseDraft: ReceiptDraft = {
  shop: 'WinMart',
  kind: 'expense',
  occurred_on: '2026-12-26',
  wallet_id: 'w1',
  lines: [
    { name: 'Thịt ba chỉ', amount: '240000', category_id: 'c1' },
    { name: 'Nước giặt', amount: '160000', category_id: 'c2' },
  ],
  discount: '15000',
  fees: '0',
  printed_total: '385000',
}

describe('suggestFix', () => {
  test('returns null when printedTotal is absent or matches total', () => {
    expect(suggestFix({ gross: 400000, discount: 15000, fees: 0, total: 385000, printedTotal: null })).toBeNull()
    expect(suggestFix({ gross: 400000, discount: 15000, fees: 0, total: 385000, printedTotal: 385000 })).toBeNull()
  })

  test('rule 1: suggests removing fees when gross - discount equals printedTotal', () => {
    expect(suggestFix({ gross: 400000, discount: 15000, fees: 30000, total: 415000, printedTotal: 385000 })).toEqual({
      kind: 'remove_fees',
      diff: 30000,
    })
  })

  test('rule 2: suggests removing discount when gross + fees equals printedTotal', () => {
    expect(suggestFix({ gross: 400000, discount: 15000, fees: 10000, total: 395000, printedTotal: 410000 })).toEqual({
      kind: 'remove_discount',
      diff: -15000,
    })
  })

  test('rule 3: suggests adding an item when printedTotal > total', () => {
    expect(suggestFix({ gross: 300000, discount: 0, fees: 0, total: 300000, printedTotal: 325000 })).toEqual({
      kind: 'add_item',
      amount: 25000,
      diff: -25000,
    })
  })

  test('rule 4: suggests reducing discount when printedTotal < total', () => {
    expect(suggestFix({ gross: 400000, discount: 10000, fees: 0, total: 390000, printedTotal: 375000 })).toEqual({
      kind: 'reduce_discount',
      amount: 15000,
      diff: 15000,
    })
  })
})

describe('draftTotals, applyFix, toArguments, and dirty tracking', () => {
  test('computes totals and updates when lines or fixes change', () => {
    expect(draftTotals(baseDraft)).toEqual({
      gross: 400000,
      discount: 15000,
      fees: 0,
      total: 385000,
      printedTotal: 385000,
      groupCount: 2,
    })

    const withMissing = applyFix(baseDraft, { kind: 'add_item', amount: 15000, diff: -15000 }, 'Món thêm')
    expect(withMissing.lines).toHaveLength(3)
    expect(draftTotals(withMissing).total).toBe(400000)
    expect(isDraftDirty(baseDraft, withMissing)).toBe(true)
    expect(isDraftDirty(baseDraft, { ...baseDraft })).toBe(false)

    const reduced = applyFix(baseDraft, { kind: 'reduce_discount', amount: 5000, diff: 5000 }, 'Món')
    expect(reduced.discount).toBe('20000')
    expect(draftTotals(reduced).total).toBe(380000)
  })

  test('formats arguments without extra fields and strips data url header', () => {
    const args = toArguments({ ...baseDraft, shop: '  WinMart  ' })
    expect(args.shop).toBe('WinMart')
    expect(args.discount).toBe('15000')
    expect(args.fees).toBe('0')
    expect('total' in args).toBe(false)
    expect('groups' in args).toBe(false)
    expect(stripDataUrl('data:image/jpeg;base64,ABC123')).toBe('ABC123')
  })
})
