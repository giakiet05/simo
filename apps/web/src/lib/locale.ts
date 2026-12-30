import { createContext, useContext } from 'react'
import en from '@shared/i18n/en.json'
import vi from '@shared/i18n/vi.json'
import { daysBetween, toDate, todayIn, type Day, type Month } from './dates.ts'
import type { Separators } from './formula.ts'

/** Name of a text in the shared dictionaries. */
export type TextKey = keyof typeof vi
export type Language = 'vi' | 'en'

const dictionaries: Record<Language, Record<TextKey, string>> = { vi, en }

/** Reports whether a computed name exists in the dictionaries. */
export function isTextKey(key: string): key is TextKey {
  return key in vi
}

/** Replaces {name} placeholders. */
export function fill(text: string, values: Record<string, string | number> = {}): string {
  return text.replace(/\{(\w+)\}/g, (whole, name: string) => String(values[name] ?? whole))
}

/** Numbers are written alike in every language: 1,250,000.5. */
const separators: Separators = { group: ',', decimal: '.' }

/** Writes a number with separators and at most the given decimals. */
export function number(value: number, decimals = 2): string {
  return new Intl.NumberFormat('en', { maximumFractionDigits: decimals }).format(value)
}

const units: Record<Language, [number, string][]> = {
  vi: [[1e9, ' tỷ'], [1e6, ' tr'], [1e3, 'k']],
  en: [[1e9, 'b'], [1e6, 'm'], [1e3, 'k']],
}

/** Every language, currency and calendar rule of the signed-in user. */
export function createLocale(language: Language, currency: string, timezone: string, now?: Date) {
  const words = dictionaries[language]
  const today = todayIn(timezone, now)
  const t = (key: TextKey, values?: Record<string, string | number>) => fill(words[key], values)
  const format = (day: Day, options: Intl.DateTimeFormatOptions) =>
    new Intl.DateTimeFormat(language === 'vi' ? 'vi' : 'en-GB', { ...options, timeZone: 'UTC' }).format(toDate(day))

  /** Formats an amount with its currency, for example 1,250,000đ. */
  const money = (amount: string | number): string => {
    const value = Number(amount)
    if (currency !== 'VND') {
      return new Intl.NumberFormat('en', { style: 'currency', currency, currencyDisplay: 'narrowSymbol' }).format(value)
    }
    return `${value < 0 ? '−' : ''}${number(Math.abs(value))}đ`
  }

  /** Formats a change with an explicit sign. */
  const signed = (amount: string | number): string => (Number(amount) > 0 ? '+' : '') + money(amount)

  /** Formats an income with a plus sign or an expense with a minus sign. */
  const flow = (kind: string, amount: string | number): string => signed(kind === 'income' || kind === 'refund' ? Number(amount) : -Number(amount))

  /** Formats amounts briefly in one shared unit, for example ["4.55", "7 tr"]. */
  const inUnit = (values: number[]): string[] => {
    const largest = Math.max(...values.map(Math.abs))
    const [size, unit] = units[language].find(([limit]) => largest >= limit) ?? [1, '']
    return values.map((value, index) => number(value / size) + (index === values.length - 1 ? unit : ''))
  }

  /** Formats one amount briefly, for example 45k or 4.55 tr. */
  const brief = (amount: string | number): string => (inUnit([Number(amount)])[0] ?? '').replace('-', '−')

  /** Formats an amount for the top of a narrow column, for example 21.2tr. */
  const tick = (amount: string | number): string => {
    const [size, unit] = units[language].find(([limit]) => Math.abs(Number(amount)) >= limit) ?? [1, '']
    return number(Number(amount) / size, 1).replace('-', '−') + unit.trim()
  }

  /** Formats an amount for a tight place: in full up to 10 billion, then as 12.35 tỷ. */
  const short = (amount: string | number): string => (Math.abs(Number(amount)) < 1e10 ? money(amount) : brief(amount))

  /** Formats an income or an expense for a tight place. */
  const shortFlow = (kind: string, amount: string | number): string => {
    const value = kind === 'income' || kind === 'refund' ? Number(amount) : -Number(amount)
    return (value > 0 ? '+' : '') + short(value)
  }

  /** Formats an amount inside a short sentence, for example 2.5tr. */
  const compact = (amount: string | number): string => brief(amount).replace(/\s/g, '')

  /** Formats "spent / limit" briefly. */
  const ratio = (part: string | number, whole: string | number): string => inUnit([Number(part), Number(whole)]).join(' / ')

  /** Formats a day as 24/12, with the year when it is not the current one. */
  const date = (day: Day): string => {
    const [year = '', month, dayOfMonth] = day.split('-')
    const text = `${Number(dayOfMonth)}/${Number(month)}`
    return year === today.slice(0, 4) ? text : `${text}/${year}`
  }

  /** Formats a day as "today", "yesterday" or a date. */
  const relative = (day: Day): string => {
    const distance = daysBetween(today, day)
    if (distance === 0) return t('common.today')
    if (distance === -1) return t('common.yesterday')
    if (distance === 1) return t('common.tomorrow')
    return date(day)
  }

  /** Formats the next run of something, always close enough to leave the year out. */
  const soon = (day: Day): string => {
    const text = relative(day)
    return text === date(day) ? text.split('/').slice(0, 2).join('/') : text
  }

  /** Formats a day with its weekday, for example "Thứ Ba, 22/12". */
  const dayTitle = (day: Day): string => {
    const text = relative(day)
    if (text !== date(day)) return text
    const name = format(day, { weekday: 'long' })
    return `${name.charAt(0).toUpperCase()}${name.slice(1)}, ${text}`
  }

  /** Formats a month alone, for example "Tháng 12", where the year is already on screen. */
  const monthName = (value: Month): string =>
    language === 'vi' ? t('common.month', { month: Number(value.slice(5)) }) : format(`${value}-01`, { month: 'long' })

  /** Formats a month with its year, for example "Tháng 12, 2026". */
  const month = (value: Month): string => `${monthName(value)}${language === 'vi' ? ',' : ''} ${value.slice(0, 4)}`

  /** Formats a month for the middle of a sentence, without the year when it is the current one. */
  const monthInline = (value: Month): string => {
    const text = value.slice(0, 4) === today.slice(0, 4) ? monthName(value) : month(value)
    return language === 'vi' ? text.toLowerCase() : text
  }

  /** Formats a month for a chart axis. */
  const monthTick = (value: Month): string => (language === 'vi' ? `T${Number(value.slice(5))}` : format(`${value}-01`, { month: 'short' }))

  /** Short weekday name; 1 is Monday. */
  const weekdayName = (day: number): string =>
    language === 'vi' ? (day === 7 ? 'CN' : `T${day + 1}`) : (['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'][day - 1] ?? '')

  /** Formats an instant as a time and date in the user's time zone. */
  const instant = (iso: string): string =>
    new Intl.DateTimeFormat(language === 'vi' ? 'vi' : 'en-GB', { timeZone: timezone, hour: '2-digit', minute: '2-digit', day: 'numeric', month: 'numeric', year: 'numeric' }).format(new Date(iso))

  /** Formats an instant as a time of day. */
  const time = (at: number | string): string =>
    new Intl.DateTimeFormat('en-GB', { timeZone: timezone, hour: '2-digit', minute: '2-digit' }).format(new Date(at))

  return {
    language, currency, timezone, today, separators, t, money, signed, flow, short, shortFlow, brief, compact, tick, ratio, date, relative, soon, dayTitle,
    month, monthName, monthInline, monthTick, weekdayName, instant, time,
  }
}

export type Locale = ReturnType<typeof createLocale>

export const LocaleContext = createContext<Locale | null>(null)

/** Returns the formatting rules of the signed-in user. */
export function useLocale(): Locale {
  const locale = useContext(LocaleContext)
  if (!locale) throw new Error('LocaleContext is missing')
  return locale
}
