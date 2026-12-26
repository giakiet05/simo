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
