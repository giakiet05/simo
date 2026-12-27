import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderToStaticMarkup } from 'react-dom/server'
import { MemoryRouter } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import type { ChatCard } from '../../api/types.ts'
import { LocaleContext, createLocale } from '../../lib/locale.ts'
import { GoalsPage } from '../goals/GoalsPage.tsx'
import { CardView } from './cards.tsx'
import type { LimitPlanPayload, PurchasePayload } from './payloads.ts'

vi.mock('react-dom', async (importOriginal) => {
  const actual = await importOriginal<typeof import('react-dom')>()
  return { ...actual, createPortal: (node: unknown) => node }
})

const locale = createLocale('vi', 'VND', 'Asia/Ho_Chi_Minh', new Date('2026-12-27T05:00:00Z'))

function renderCard(card: ChatCard): string {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <LocaleContext.Provider value={locale}>
        <MemoryRouter>
          <CardView card={card} onAsk={() => {}} busy={false} />
        </MemoryRouter>
      </LocaleContext.Provider>
    </QueryClientProvider>,
  )
}

describe('purchase card', () => {
  it('renders single-column ok verdict with goal rows', () => {
    const payload: PurchasePayload = {
      name: 'Tai nghe',
      amount: '3000000',
      keep: '7500000',
      income: { amount: '18000000', day: 5, source: 'rule' },
      day: {
        on: '2026-12-27',
        verdict: 'ok',
        lowest_balance: '28500000',
        lowest_on: '2027-01-04',
        reserved_for_goals: '12000000',
        free: '16500000',
        from_goals: '0',
        delays: [],
      },
      wait: null,
      low_confidence: false,
    }
    const html = renderCard({ type: 'purchase', payload })
    expect(html).toContain('Tai nghe')
    expect(html).toContain('Được')
    expect(html).toContain('Thấp nhất còn, 4/1')
    expect(html).toContain('28.5 tr')
    expect(html).toContain('Đã để dành')
    expect(html).toContain('Còn dùng được')
    expect(html).toContain('Tính lương 18 tr ngày 5, giữ lại 7.5 tr để chi tiêu')
    expect(html).not.toContain('Để dành mua')
  })

  it('renders two-column tight verdict with wait date', () => {
    const payload: PurchasePayload = {
      name: 'Máy ảnh',
      amount: '15000000',
      keep: '7500000',
      income: { amount: '18000000', day: 5, source: 'rule' },
      day: {
        on: '2026-12-27',
        verdict: 'tight',
        lowest_balance: '16500000',
        lowest_on: '2027-01-04',
        reserved_for_goals: '12000000',
        free: '4500000',
        from_goals: '0',
        delays: [],
      },
      wait: {
        on: '2027-01-05',
        verdict: 'ok',
        lowest_balance: '22250000',
        lowest_on: '2027-02-04',
        reserved_for_goals: '14000000',
        free: '8250000',
        from_goals: '0',
        delays: [],
      },
      low_confidence: false,
    }
    const html = renderCard({ type: 'purchase', payload })
    expect(html).toContain('Sát tiền')
    expect(html).toContain('Mua hôm nay')
    expect(html).toContain('Đợi 5/1')
    expect(html).toContain('4.5 tr')
    expect(html).toContain('8.25 tr')
  })

  it('renders two-column not-yet verdict with delays and save-for CTA', () => {
    const payload: PurchasePayload = {
      name: 'Laptop',
      amount: '25000000',
      keep: '7500000',
      income: { amount: '18000000', day: 5, source: 'stated' },
      day: {
        on: '2026-12-27',
        verdict: 'goals',
        lowest_balance: '6500000',
        lowest_on: '2027-01-04',
        reserved_for_goals: '12000000',
        free: '-5500000',
        from_goals: '5500000',
        delays: [{ goal_id: 'g1', name: 'iPhone', amount: '5500000', months: 3 }],
      },
      wait: {
        on: '2027-04-05',
        verdict: 'ok',
        lowest_balance: '30500000',
        lowest_on: '2027-05-04',
        reserved_for_goals: '20000000',
        free: '10500000',
        from_goals: '0',
        delays: [],
      },
      low_confidence: true,
    }
    const html = renderCard({ type: 'purchase', payload })
    expect(html).toContain('Chưa nên')
    expect(html).toContain('Đợi 5/4')
    expect(html).toContain('Lấy từ mục tiêu')
    expect(html).toContain('iPhone')
    expect(html).toContain('Chậm 3 tháng')
    expect(html).toContain('Như cũ')
    expect(html).toContain('Để dành mua Laptop')
    expect(html).toContain('Ít dữ liệu, số này chưa chắc')
  })

  it('omits goal rows when user has no goals', () => {
    const payload: PurchasePayload = {
      name: 'Xe đạp',
      amount: '5000000',
      keep: '3000000',
      income: null,
      day: {
        on: '2026-12-27',
        verdict: 'ok',
        lowest_balance: '10000000',
        lowest_on: '2027-01-04',
        reserved_for_goals: '0',
        free: '10000000',
        from_goals: '0',
        delays: [],
      },
      wait: null,
      low_confidence: false,
    }
    const html = renderCard({ type: 'purchase', payload })
    expect(html).toContain('Thấp nhất còn, 4/1')
    expect(html).not.toContain('Đã để dành')
    expect(html).not.toContain('Còn dùng được')
    expect(html).toContain('Giữ lại 3 tr để chi tiêu')
  })
})

describe('limit_plan card', () => {
  const payload: LimitPlanPayload = {
    items: [
      { category_id: 'c1', name: 'Ăn uống', icon: 'food', color: '#E0531A', usual: '4200000', limit: '3370000', cut: '830000' },
      { category_id: 'c2', name: 'Mua sắm', icon: 'bag', color: '#D22F74', usual: '2600000', limit: '1880000', cut: '720000' },
    ],
    save: '2000000',
    freed: '1550000',
    enough: false,
    months_used: 3,
  }

  it('renders pending proposal with apply and skip buttons', () => {
    const html = renderCard({ type: 'limit_plan', action_id: 'a1', status: 'pending', payload })
    expect(html).toContain('Ăn uống')
    expect(html).toContain('Thường chi 4,200,000đ')
    expect(html).toContain('3,370,000đ')
    expect(html).toContain('bớt 830k')
    expect(html).toContain('Dư thêm mỗi tháng')
    expect(html).toContain('1,550,000đ')
    expect(html).toContain('Đặt hạn mức')
    expect(html).toContain('Bỏ qua')
  })

  it('renders applied state with undo button and cancelled state as skipped', () => {
    const doneHtml = renderCard({ type: 'limit_plan', action_id: 'a1', undo_id: 'u1', status: 'done', payload })
    expect(doneHtml).toContain('Đã đặt hạn mức')
    expect(doneHtml).toContain('Hoàn tác')

    const cancelledHtml = renderCard({ type: 'limit_plan', action_id: 'a1', status: 'cancelled', payload })
    expect(cancelledHtml).toContain('Đã bỏ qua')
  })
})

describe('GoalsPage prefill', () => {
  it('opens GoalForm prefilled from router state', () => {
    vi.stubGlobal('document', { body: {} })
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const html = renderToStaticMarkup(
      <QueryClientProvider client={client}>
        <LocaleContext.Provider value={locale}>
          <MemoryRouter initialEntries={[{ pathname: '/goals', state: { prefill: { name: 'Laptop', target_amount: '25000000', target_date: '2027-04-05' } } }]}>
            <GoalsPage />
          </MemoryRouter>
        </LocaleContext.Provider>
      </QueryClientProvider>,
    )
    vi.unstubAllGlobals()
    expect(html).toContain('Laptop')
    expect(html).toContain('25,000,000')
    expect(html).toContain('2027-04-05')
  })
})
