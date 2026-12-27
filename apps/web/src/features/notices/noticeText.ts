import type { Notice } from '../../api/types.ts'
import { daysBetween, todayIn, type Day } from '../../lib/dates.ts'
import type { createLocale } from '../../lib/locale.ts'

export type Locale = ReturnType<typeof createLocale>

/** One category row inside a weekly summary notice card. */
export interface WeekTopCategory {
  category_id?: string | null
  name: string | null
  icon: string | null
  color: string | null
  total: string
}

/** Standard two-line notice row rendered in the list. */
export interface StandardNoticeView {
  type: 'row'
  id: string
  kind: 'limit_soon' | 'limit_over' | 'short' | 'price' | 'regular'
  createdDay: Day
  title: string
  detail: string
  icon: string | null
  color: string | null
  categoryId?: string
  walletId?: string
  missing?: string
}

/** Weekly summary card rendered in the list. */
export interface WeekNoticeView {
  type: 'week'
  id: string
  kind: 'week'
  createdDay: Day
  title: string
  spent: string
  comparison: string | null
  comparisonLess: boolean
  from: Day
  to: Day
  top: WeekTopCategory[]
}

export type NoticeView = StandardNoticeView | WeekNoticeView

function text(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

function nullableText(value: unknown): string | null {
  return typeof value === 'string' && value.length > 0 ? value : null
}

/**
 * Formats a target date relative to the notice's creation day. Only uses "today" or
 * "tomorrow" when the user is viewing the notice on the day it was created.
 */
export function formatNoticeWhen(targetDay: Day, createdDay: Day, locale: Locale): string {
  if (createdDay === locale.today) {
    const diff = daysBetween(createdDay, targetDay)
    if (diff === 0) return locale.t('notices.whenToday')
    if (diff === 1) return locale.t('notices.whenTomorrow')
  }
  return locale.date(targetDay)
}

/**
 * Turns a raw notice from the API into localized display fields. Returns null for unknown
 * kinds so older clients safely skip new notice types added by the server.
 */
export function describeNotice(notice: Notice, locale: Locale): NoticeView | null {
  const { t, money, date, timezone } = locale
  const createdDay = todayIn(timezone, new Date(notice.created_at))
  const data = notice.data

  switch (notice.kind) {
    case 'limit_soon': {
      const name = text(data.name)
      const on = text(data.on)
      const limit = text(data.limit)
      return {
        type: 'row',
        id: notice.id,
        kind: 'limit_soon',
        createdDay,
        title: t('notices.limitSoon', { name }),
        detail: t('notices.limitSoonText', { date: date(on), limit: money(limit) }),
        icon: nullableText(data.icon),
        color: nullableText(data.color),
        categoryId: text(data.category_id),
      }
    }
    case 'limit_over': {
      const name = text(data.name)
      const over = text(data.over)
      return {
        type: 'row',
        id: notice.id,
        kind: 'limit_over',
        createdDay,
        title: t('notices.limitOver', { name }),
        detail: t('notices.limitOverText', { over: money(over) }),
        icon: nullableText(data.icon),
        color: nullableText(data.color),
        categoryId: text(data.category_id),
      }
    }
    case 'short': {
      const wallet = text(data.wallet_name)
      const ruleName = text(data.rule_name)
      const on = text(data.on)
      const missing = text(data.missing)
      return {
        type: 'row',
        id: notice.id,
        kind: 'short',
        createdDay,
        title: t('notices.short', { wallet }),
        detail: t('notices.shortText', {
          when: formatNoticeWhen(on, createdDay, locale),
          name: ruleName,
          missing: money(missing),
        }),
        icon: nullableText(data.icon),
        color: nullableText(data.color),
        walletId: text(data.wallet_id),
        missing,
      }
    }
    case 'price': {
      const name = text(data.name)
      const amount = text(data.amount)
      const before = text(data.previous_amount)
      const up = Number(amount) > Number(before)
      return {
        type: 'row',
        id: notice.id,
        kind: 'price',
        createdDay,
        title: t(up ? 'notices.priceUp' : 'notices.priceDown', { name }),
        detail: t('notices.priceText', { amount: money(amount), before: money(before) }),
        icon: nullableText(data.icon) ?? 'bill',
        color: nullableText(data.color),
      }
    }
    case 'regular': {
      const count = typeof data.count === 'number' ? data.count : 1
      const frequency = text(data.frequency)
      const period = t(frequency === 'week' ? 'notices.periodWeek' : 'notices.periodMonth')
      return {
        type: 'row',
        id: notice.id,
        kind: 'regular',
        createdDay,
        title: count === 1
          ? t('notices.regular', { name: text(data.name), period })
          : t('notices.regularMany', { count }),
        detail: t('notices.regularText'),
        icon: nullableText(data.icon) ?? 'bill',
        color: nullableText(data.color),
      }
    }
    case 'week': {
      const from = text(data.from)
      const to = text(data.to)
      const spent = text(data.spent)
      const previous = nullableText(data.previous)
      let comparison: string | null = null
      let comparisonLess = false
      if (previous !== null) {
        const diff = Number(spent) - Number(previous)
        if (diff < 0) {
          comparison = t('notices.weekLess', { amount: money(Math.abs(diff)) })
          comparisonLess = true
        } else if (diff > 0) {
          comparison = t('notices.weekMore', { amount: money(diff) })
        } else {
          comparison = t('notices.weekSame')
        }
      }
      const rawTop = Array.isArray(data.top) ? data.top : []
      const top: WeekTopCategory[] = rawTop.map((item: Record<string, unknown>) => ({
        category_id: nullableText(item.category_id),
        name: nullableText(item.name),
        icon: nullableText(item.icon),
        color: nullableText(item.color),
        total: text(item.total),
      }))
      return {
        type: 'week',
        id: notice.id,
        kind: 'week',
        createdDay,
        title: t('notices.week', { from: date(from), to: date(to) }),
        spent: money(spent),
        comparison,
        comparisonLess,
        from,
        to,
        top,
      }
    }
    default:
      return null
  }
}
