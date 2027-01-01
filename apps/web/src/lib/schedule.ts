import { addDays, addMonths, monthOf, monthRange, weekday, type Day, type Month } from './dates.ts'
import type { Locale } from './locale.ts'

export type Frequency = 'day' | 'week' | 'month' | 'year'

/** How often a recurring rule runs. The server owns the calculation of dates. */
export interface Schedule {
  frequency: Frequency
  every: number
  weekdays: number[] | null
  month_day: number | null
}

export const allWeekdays = [1, 2, 3, 4, 5, 6, 7]

function clampDay(month: Month, day: number): Day {
  const last = Number(monthRange(month).to.slice(8))
  return `${month}-${String(Math.min(day, last)).padStart(2, '0')}`
}

function nextRun(schedule: Schedule, date: Day): Day {
  const every = schedule.every || 1
  const weekdays = schedule.weekdays ?? []
  const monthDay = schedule.month_day ?? Number(date.slice(8))
  switch (schedule.frequency) {
    case 'month':
      return clampDay(addMonths(monthOf(date), every), monthDay)
    case 'year':
      return clampDay(addMonths(monthOf(date), 12 * every), monthDay)
    case 'week': {
      if (weekdays.length === 0) return addDays(date, 7 * every)
      for (let cursor = addDays(date, 1); weekday(cursor) !== 1; cursor = addDays(cursor, 1)) {
        if (weekdays.includes(weekday(cursor))) return cursor
      }
      let next = addDays(date, 1 - weekday(date) + 7 * every)
      while (!weekdays.includes(weekday(next))) next = addDays(next, 1)
      return next
    }
    default: {
      if (weekdays.length === 0) return addDays(date, every)
      let next = addDays(date, 1)
      while (!weekdays.includes(weekday(next))) next = addDays(next, 1)
      return next
    }
  }
}

/** Reports whether two days belong to the same period of a schedule. */
export function sameSchedulePeriod(schedule: Schedule, a: Day, b: Day): boolean {
  switch (schedule.frequency) {
    case 'month':
      return monthOf(a) === monthOf(b)
    case 'year':
      return a.slice(0, 4) === b.slice(0, 4)
    case 'week':
      return addDays(a, 1 - weekday(a)) === addDays(b, 1 - weekday(b))
    default:
      return a === b
  }
}

/**
 * Computes the next scheduled run after manually running an active rule on today.
 * Mirrors recurring.Schedule.NextAfterManualRun on the server.
 */
export function nextAfterManualRun(schedule: Schedule, nextRunOn: Day, today: Day): Day {
  return sameSchedulePeriod(schedule, nextRunOn, today) ? nextRun(schedule, nextRunOn) : nextRunOn
}

/** Describes a schedule in words, for example "Mỗi ngày trừ T2". */
export function describeSchedule(schedule: Schedule, { t, weekdayName }: Locale): string {
  const { frequency, every, month_day: day } = schedule
  const weekdays = schedule.weekdays ?? []
  const names = weekdays.map(weekdayName).join(', ')
  switch (frequency) {
    case 'day':
    case 'week': {
      if (every > 1) {
        if (frequency === 'day') return t('freq.everyNDays', { count: every })
        return t('freq.everyNWeeks', { count: every, days: names })
      }
      if (weekdays.length === 0 || weekdays.length === 7) return t(frequency === 'day' ? 'freq.everyDay' : 'freq.week')
      if (weekdays.join() === '1,2,3,4,5') return t('freq.weekdays')
      if (weekdays.join() === '6,7') return t('freq.weekend')
      if (weekdays.length >= 5) {
        return t('freq.everyDayBut', { days: allWeekdays.filter((item) => !weekdays.includes(item)).map(weekdayName).join(', ') })
      }
      return t('freq.onDays', { days: names })
    }
    case 'month':
      return every > 1 ? t('freq.everyNMonths', { count: every, day: day ?? 1 }) : t('freq.monthly', { day: day ?? 1 })
    case 'year':
      return every > 1 ? t('freq.everyNYears', { count: every }) : t('freq.yearly')
  }
}
