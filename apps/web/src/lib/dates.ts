/** A calendar day as YYYY-MM-DD. Days have no time zone, so they stay plain text. */
export type Day = string
/** A calendar month as YYYY-MM. */
export type Month = string

/** Returns the current day in the user's time zone. */
export function todayIn(timezone: string, now = new Date()): Day {
  // The Canadian English format is YYYY-MM-DD.
  return new Intl.DateTimeFormat('en-CA', { timeZone: timezone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(now)
}

/** Converts a day to a UTC date for arithmetic. */
export function toDate(day: Day): Date {
  return new Date(`${day}T00:00:00Z`)
}

/** Converts a UTC date back to a day. */
export function toDay(date: Date): Day {
  return date.toISOString().slice(0, 10)
}

/** Moves a day by a number of days. */
export function addDays(day: Day, count: number): Day {
  const date = toDate(day)
  date.setUTCDate(date.getUTCDate() + count)
  return toDay(date)
}

/** Counts the days from one day to another. */
export function daysBetween(from: Day, to: Day): number {
  return Math.round((toDate(to).getTime() - toDate(from).getTime()) / 86_400_000)
}

/** Returns the ISO weekday: 1 is Monday, 7 is Sunday. */
export function weekday(day: Day): number {
  return toDate(day).getUTCDay() || 7
}

/** Returns the month of a day. */
export function monthOf(day: Day): Month {
  return day.slice(0, 7)
}

/** Moves a month by a number of months. */
export function addMonths(month: Month, count: number): Month {
  const date = toDate(`${month}-01`)
  date.setUTCMonth(date.getUTCMonth() + count)
  return toDay(date).slice(0, 7)
}

/** Returns the first and last day of a month. */
export function monthRange(month: Month): { from: Day; to: Day } {
  return { from: `${month}-01`, to: addDays(`${addMonths(month, 1)}-01`, -1) }
}

/** Names of the periods offered in filters and exports. */
export const periods = ['today', 'thisWeek', 'thisMonth', 'lastMonth', 'thisYear', 'lastYear'] as const
export type Period = (typeof periods)[number]

/** Returns the first and last day of a named period. */
export function periodRange(period: Period, today: Day): { from: Day; to: Day } {
  switch (period) {
    case 'today':
      return { from: today, to: today }
    case 'thisWeek': {
      const from = addDays(today, 1 - weekday(today))
      return { from, to: addDays(from, 6) }
    }
    case 'thisMonth':
      return monthRange(monthOf(today))
    case 'lastMonth':
      return monthRange(addMonths(monthOf(today), -1))
    case 'thisYear':
      return yearRange(Number(today.slice(0, 4)))
    case 'lastYear':
      return yearRange(Number(today.slice(0, 4)) - 1)
  }
}

function yearRange(year: number): { from: Day; to: Day } {
  return { from: `${year}-01-01`, to: `${year}-12-31` }
}

/** Returns the name of the period with exactly these days, if there is one. */
export function periodOf(from: Day | undefined, to: Day | undefined, today: Day): Period | undefined {
  return periods.find((period) => {
    const range = periodRange(period, today)
    return range.from === from && range.to === to
  })
}
