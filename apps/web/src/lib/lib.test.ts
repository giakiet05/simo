import { describe, expect, test } from 'vitest'
import en from '@shared/i18n/en.json'
import vi from '@shared/i18n/vi.json'
import { readAllowance, timeLeft } from '../features/assistant/allowance.ts'
import { amountSize, readable, tint } from './color.ts'
import { addMonths, daysBetween, monthRange, periodOf, periodRange, todayIn, weekday } from './dates.ts'
import { evaluate, exceeds, groupDigits, isCalculation, maxAmount, toAmount } from './formula.ts'
import { limitUse } from './limit.ts'
import { createLocale } from './locale.ts'
import { moved } from './order.ts'
import { ringParts } from './ring.ts'
import { describeSchedule, nextAfterManualRun } from './schedule.ts'
import { newId } from './uuid.ts'

const marks = { group: ',', decimal: '.' }
const now = new Date('2026-12-25T05:00:00Z')
const locale = createLocale('vi', 'VND', 'Asia/Ho_Chi_Minh', now)
const english = createLocale('en', 'USD', 'America/New_York', now)

describe('texts', () => {
  test('both languages have the same keys and placeholders', () => {
    expect(Object.keys(en)).toEqual(Object.keys(vi))
    const holes = (text: string) => (text.match(/\{\w+\}/g) ?? []).toSorted()
    for (const [key, text] of Object.entries(vi)) expect(holes(en[key as keyof typeof en]), key).toEqual(holes(text))
  })
})

describe('assistant allowance', () => {
  const data = { left_percent: 0, resets_at: '2026-12-27T17:00:00Z' }
  test('one loaded before the last reset is full again', () => {
    expect(readAllowance(data, Date.parse('2026-12-27T16:59:00Z'))?.left).toBe(0)
    expect(readAllowance(data, Date.parse('2026-12-29T18:00:00Z'))).toEqual({ left: 100, resetsAt: new Date('2026-12-30T17:00:00Z') })
    expect(readAllowance(undefined)).toBeNull()
  })
  test('the time left never reads as zero', () => {
    const resetsAt = new Date('2026-12-27T17:00:00Z')
    expect(timeLeft(resetsAt, Date.parse('2026-12-27T11:40:00Z'))).toEqual({ hours: 5, minutes: 20 })
    expect(timeLeft(resetsAt, Date.parse('2026-12-27T16:59:50Z'))).toEqual({ hours: 0, minutes: 1 })
  })
})

describe('ring', () => {
  const part = (name: string, total: number) => ({ key: name, name, color: null, total })
  test('joins small parts and leaves out empty ones', () => {
    const { parts, small } = ringParts([part('bills', 2), part('home', 60), part('gym', 0), part('food', 35), part('bus', 3)])
    expect(parts.map((item) => item.name)).toEqual(['home', 'food'])
    expect(small.map((item) => item.name)).toEqual(['bus', 'bills'])
  })
  test('keeps a single small part', () => {
    const { parts, small } = ringParts([part('home', 98), part('bus', 2)])
    expect([parts.length, small.length]).toEqual([2, 0])
  })
})

describe('limits', () => {
  test.each([[749, 'ok'], [750, 'near'], [1000, 'near'], [1001, 'over']])('%i of 1000 is %s', (total, state) => expect(limitUse(total, '1000').state).toBe(state))
  test('counts the part over the limit', () => {
    expect(limitUse('4320000', '4000000')).toEqual({ percent: 108, over: 320000, state: 'over' })
    expect(limitUse('1', '4').over).toBe(0)
  })
  test('amounts in a sentence have no space', () => expect([locale.compact(2_500_000), locale.compact(850_000), english.compact(6_000_000)]).toEqual(['2.5tr', '850k', '6m']))
})

test('a moved item stays inside the list', () => {
  expect(moved(['a', 'b', 'c'], 'c', 0)).toEqual(['c', 'a', 'b'])
  expect(moved(['a', 'b', 'c'], 'a', 1)).toEqual(['b', 'a', 'c'])
  expect(moved(['a', 'b', 'c'], 'a', 9)).toEqual(['b', 'c', 'a'])
  expect(moved(['a', 'b', 'c'], 'a', -1)).toEqual(['a', 'b', 'c'])
})

test('periods are recognized by their days', () => {
  expect(periodRange('lastYear', '2026-12-25')).toEqual({ from: '2025-01-01', to: '2025-12-31' })
  expect(periodOf('2026-12-01', '2026-12-31', '2026-12-25')).toBe('thisMonth')
  expect(periodOf('2026-12-02', '2026-12-31', '2026-12-25')).toBeUndefined()
})

describe('formula', () => {
  test.each([
    ['45,000+20,000', 65000], ['45,000 × 2 + 1,000', 91000], ['100,000÷3', 33333.33], ['1.5×2', 3], ['-5+10', 5], ['10-2×3', 4],
  ])('%s', (text, value) => expect(evaluate(text, marks)).toBe(value))
  test.each(['', '5+', '+5', '5++5', '1/0', 'abc', '5 5a', '1.2.3'])('rejects %s', (text) => expect(evaluate(text, marks)).toBeNull())
  test('groups digits while typing', () => {
    expect(groupDigits('45000+20000', marks)).toBe('45,000+20,000')
    expect(groupDigits('1234567.891', marks)).toBe('1,234,567.89')
    expect(groupDigits('0045*2', marks)).toBe('45×2')
    expect(['999,999,999', '1,000,000,000', '5+1000000000', '999,999,999×2'].map((text) => exceeds(text, marks, maxAmount))).toEqual([false, true, true, false])
  })
  test('knows a calculation from a number', () => {
    expect(isCalculation('45,000', marks)).toBe(false)
    expect(isCalculation('45,000+1', marks)).toBe(true)
  })
  test('writes API amounts', () => {
    expect(toAmount(65000)).toBe('65000')
    expect(toAmount(12.5)).toBe('12.50')
  })
})

describe('dates', () => {
  test('today follows the time zone', () => {
    const late = new Date('2026-12-25T18:00:00Z')
    expect(todayIn('Asia/Ho_Chi_Minh', late)).toBe('2026-12-26')
    expect(todayIn('America/New_York', late)).toBe('2026-12-25')
  })
  test('ranges', () => {
    expect(monthRange('2028-02')).toEqual({ from: '2028-02-01', to: '2028-02-29' })
    expect(addMonths('2026-12', 1)).toBe('2027-01')
    expect(daysBetween('2026-12-25', '2027-01-01')).toBe(7)
    expect(weekday('2026-12-27')).toBe(7)
    expect(periodRange('thisWeek', '2026-12-27')).toEqual({ from: '2026-12-21', to: '2026-12-27' })
  })
})

describe('locale', () => {
  test('money', () => {
    expect(locale.money('1250000')).toBe('1,250,000đ')
    expect(locale.money('-250000')).toBe('−250,000đ')
    expect(locale.signed('35000000')).toBe('+35,000,000đ')
    expect(english.money('1250.5')).toBe('$1,250.50')
    expect(locale.brief('45000')).toBe('45k')
    expect(['9999999999', '-12345678900'].map(locale.short)).toEqual(['9,999,999,999đ', '−12.35 tỷ'])
    expect([locale.shortFlow('income', '12345678900'), locale.shortFlow('expense', '5')]).toEqual(['+12.35 tỷ', '−5đ'])
    expect(['25,000đ', '−999,999,999đ', '+9,999,999,999đ'].map(amountSize)).toEqual(['', 'text-[0.93em]', 'text-[0.86em]'])
    expect(locale.tick('21240000')).toBe('21.2tr')
    expect(locale.flow('expense', '45000')).toBe('−45,000đ')
    expect(locale.flow('income', '45000')).toBe('+45,000đ')
    expect(locale.flow('expense', '0')).toBe('0đ')
    expect(locale.ratio('4550000', '7000000')).toBe('4.55 / 7 tr')
    expect(locale.ratio('0', '0')).toBe('0 / 0')
  })
  test('days and months', () => {
    expect(locale.relative('2026-12-24')).toBe('Hôm qua')
    expect(locale.dayTitle('2026-12-22')).toBe('Thứ Ba, 22/12')
    expect(locale.date('2025-08-01')).toBe('1/8/2025')
    expect(locale.month('2026-12')).toBe('Tháng 12, 2026')
    expect(locale.monthName('2025-12')).toBe('Tháng 12')
    expect(locale.monthInline('2026-12')).toBe('tháng 12')
    expect(locale.monthInline('2025-12')).toBe('tháng 12, 2025')
    expect(english.month('2025-12')).toBe('December 2025')
    expect(locale.weekdayName(7)).toBe('CN')
  })
})

describe('schedule', () => {
  const say = (frequency: 'day' | 'week' | 'month' | 'year', every: number, weekdays: number[] | null, month_day: number | null = null) =>
    describeSchedule({ frequency, every, weekdays, month_day }, locale)
  test('words', () => {
    expect(say('day', 1, null)).toBe('Mỗi ngày')
    expect(say('day', 1, [2, 3, 4, 5, 6, 7])).toBe('Mỗi ngày trừ T2')
    expect(say('day', 1, [1, 2, 3, 4, 5])).toBe('T2 đến T6')
    expect(say('week', 2, [1, 4])).toBe('T2, T5, mỗi 2 tuần')
    expect(say('month', 1, null, 5)).toBe('Ngày 5 mỗi tháng')
    expect(say('year', 1, null, 5)).toBe('Mỗi năm')
  })
  test('next after manual run', () => {
    expect(nextAfterManualRun({ frequency: 'month', every: 1, weekdays: null, month_day: 1 }, '2027-01-01', '2026-12-31')).toBe('2027-01-01')
    expect(nextAfterManualRun({ frequency: 'month', every: 1, weekdays: null, month_day: 2 }, '2027-01-02', '2027-01-01')).toBe('2027-02-02')
    expect(nextAfterManualRun({ frequency: 'month', every: 1, weekdays: null, month_day: 2 }, '2027-02-02', '2027-01-05')).toBe('2027-02-02')
    expect(nextAfterManualRun({ frequency: 'week', every: 1, weekdays: [5], month_day: null }, '2027-01-08', '2027-01-04')).toBe('2027-01-15')
    expect(nextAfterManualRun({ frequency: 'week', every: 1, weekdays: [1, 3, 5], month_day: null }, '2027-01-04', '2027-01-03')).toBe('2027-01-04')
    expect(nextAfterManualRun({ frequency: 'year', every: 1, weekdays: null, month_day: 15 }, '2027-06-15', '2027-01-01')).toBe('2028-06-15')
    expect(nextAfterManualRun({ frequency: 'day', every: 1, weekdays: null, month_day: null }, '2027-01-01', '2027-01-01')).toBe('2027-01-02')
  })
})

test('new ids are version 7 and sort by time', () => {
  expect(newId()).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
  expect(newId(1000) < newId(2000)).toBe(true)
})

test('colors stay readable', () => {
  expect(tint('#000000', 0.5)).toBe('#808080')
  expect(readable('#0B6F67')).toBe('#0B6F67')
  expect(readable('#FFFF00')).not.toBe('#FFFF00')
})
