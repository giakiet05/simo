import { describe, expect, it } from 'vitest'
import type { Notice } from '../../api/types.ts'
import { createLocale } from '../../lib/locale.ts'
import { describeNotice } from './noticeText.ts'

const createdAt = '2026-12-14T01:00:00Z' // 08:00 Asia/Ho_Chi_Minh on 2026-12-14
const sameDay = new Date('2026-12-14T03:00:00Z')
const nextDay = new Date('2026-12-15T03:00:00Z')

describe('describeNotice', () => {
  it('renders every notice kind in Vietnamese and English', () => {
    const vi = createLocale('vi', 'VND', 'Asia/Ho_Chi_Minh', sameDay)
    const en = createLocale('en', 'VND', 'Asia/Ho_Chi_Minh', sameDay)

    const limitSoon: Notice = {
      id: '1', kind: 'limit_soon', created_at: createdAt, read: false,
      data: { category_id: 'c1', name: 'Ăn uống', icon: 'food', color: '#E0531A', on: '2026-12-20', limit: '6000000' },
    }
    expect(describeNotice(limitSoon, vi)).toMatchObject({
      title: 'Ăn uống sắp vượt hạn mức',
      detail: 'Khoảng 20/12 là hết 6,000,000đ',
    })
    expect(describeNotice(limitSoon, en)).toMatchObject({
      title: 'Ăn uống is heading over its limit',
      detail: '6,000,000đ runs out around 20/12',
    })

    const limitOver: Notice = {
      id: '2', kind: 'limit_over', created_at: createdAt, read: false,
      data: { category_id: 'c2', name: 'Mua sắm', icon: 'bag', color: '#D22F74', over: '320000', limit: '2000000' },
    }
    expect(describeNotice(limitOver, vi)).toMatchObject({
      title: 'Mua sắm đã vượt hạn mức',
      detail: 'Vượt 320,000đ',
    })
    expect(describeNotice(limitOver, en)).toMatchObject({
      title: 'Mua sắm is over its limit',
      detail: '320,000đ over',
    })

    const shortfall: Notice = {
      id: '3', kind: 'short', created_at: createdAt, read: false,
      data: { wallet_id: 'w1', wallet_name: 'MoMo', icon: 'phone', color: '#B02A9A', rule_id: 'r1', rule_name: 'Netflix', on: '2026-12-15', missing: '80000' },
    }
    expect(describeNotice(shortfall, vi)).toMatchObject({
      title: 'MoMo sắp thiếu tiền',
      detail: 'Mai trả Netflix, còn thiếu 80,000đ',
    })
    expect(describeNotice(shortfall, en)).toMatchObject({
      title: 'MoMo will run short',
      detail: 'Netflix is due tomorrow, 80,000đ missing',
    })

    // Viewed on another day: always shows the calendar date instead of "Mai" / "tomorrow".
    const viLater = createLocale('vi', 'VND', 'Asia/Ho_Chi_Minh', nextDay)
    expect(describeNotice(shortfall, viLater)).toMatchObject({
      detail: '15/12 trả Netflix, còn thiếu 80,000đ',
    })

    const priceUp: Notice = {
      id: '4', kind: 'price', created_at: createdAt, read: false,
      data: { key: 'icloud', name: 'iCloud', amount: '79000', previous_amount: '59000' },
    }
    expect(describeNotice(priceUp, vi)).toMatchObject({
      title: 'iCloud tăng giá',
      detail: '79,000đ, trước là 59,000đ',
    })
    expect(describeNotice(priceUp, en)).toMatchObject({
      title: 'iCloud costs more',
      detail: '79,000đ, was 59,000đ',
    })

    const priceDown: Notice = {
      id: '5', kind: 'price', created_at: createdAt, read: false,
      data: { key: 'spotify', name: 'Spotify', amount: '49000', previous_amount: '59000' },
    }
    expect(describeNotice(priceDown, vi)?.type === 'row' && describeNotice(priceDown, vi)).toMatchObject({
      title: 'Spotify giảm giá',
    })
    expect(describeNotice(priceDown, en)).toMatchObject({
      title: 'Spotify costs less',
    })

    const regularOne: Notice = {
      id: '6', kind: 'regular', created_at: createdAt, read: false,
      data: { count: 1, name: 'ChatGPT Plus', frequency: 'month' },
    }
    expect(describeNotice(regularOne, vi)).toMatchObject({
      title: 'ChatGPT Plus trả đều mỗi tháng',
      detail: 'Thêm định kỳ để khỏi ghi tay',
    })
    expect(describeNotice(regularOne, en)).toMatchObject({
      title: 'ChatGPT Plus repeats every month',
      detail: 'Make it recurring to stop typing it',
    })

    const regularMany: Notice = {
      id: '7', kind: 'regular', created_at: createdAt, read: false,
      data: { count: 3 },
    }
    expect(describeNotice(regularMany, vi)).toMatchObject({
      title: 'Tìm thấy 3 khoản trả đều',
    })
    expect(describeNotice(regularMany, en)).toMatchObject({
      title: '3 regular payments found',
    })

    const week: Notice = {
      id: '8', kind: 'week', created_at: createdAt, read: false,
      data: {
        from: '2026-12-07', to: '2026-12-13', spent: '3420000', previous: '4180000',
        top: [{ category_id: 'c1', name: 'Ăn uống', icon: 'food', color: '#E0531A', total: '1350000' }],
      },
    }
    expect(describeNotice(week, vi)).toMatchObject({
      type: 'week',
      title: 'Tuần 7/12 đến 13/12',
      spent: '3,420,000đ',
      comparison: 'Ít hơn tuần trước 760,000đ',
      comparisonLess: true,
    })
    expect(describeNotice(week, en)).toMatchObject({
      type: 'week',
      title: 'Week 7/12 to 13/12',
      spent: '3,420,000đ',
      comparison: '760,000đ less than last week',
      comparisonLess: true,
    })
  })

  it('ignores unknown notice kinds', () => {
    const vi = createLocale('vi', 'VND', 'Asia/Ho_Chi_Minh', sameDay)
    const unknown: Notice = { id: '9', kind: 'future_kind', created_at: createdAt, read: false, data: {} }
    expect(describeNotice(unknown, vi)).toBeNull()
  })
})
