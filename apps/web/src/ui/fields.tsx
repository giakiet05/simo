import { Calendar, ChevronDown } from 'lucide-react'
import { useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { addDays } from '../lib/dates.ts'
import { evaluate, exceeds, groupDigits, isCalculation, maxAmount, normalize, toAmount, type Separators } from '../lib/formula.ts'
import { useLocale, type TextKey } from '../lib/locale.ts'
import { showToast } from './toast.ts'

const box = 'h-13 w-full min-w-0 rounded-[18px] border-0 bg-card px-4 text-base font-medium placeholder:font-normal placeholder:text-[#71807d]'

/** Puts a label above a control. */
export function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    // oxlint-disable-next-line jsx-a11y/label-has-associated-control -- the control is the child
    <label className="flex min-w-0 flex-col gap-1.5 text-sm text-muted *:not-first:text-ink">
      <span>{label}</span>
      {children}
    </label>
  )
}

interface TextFieldProps {
  label: string
  value: string
  onChange: (value: string) => void
  placeholder?: string
  autoFocus?: boolean
  maxLength?: number
}

/** A labelled line of text. */
export function TextField({ label, value, onChange, maxLength = 200, ...rest }: TextFieldProps) {
  return (
    <Field label={label}>
      <input {...rest} type="text" value={value} maxLength={maxLength} onChange={(event) => onChange(event.target.value)} className={box} />
    </Field>
  )
}

/** A labelled day. */
export function DateField({ label, value, onChange, min }: { label: string; value: string; onChange: (value: string) => void; min?: string }) {
  return (
    <Field label={label}>
      <span className="relative block">
        <input type="date" required value={value} min={min} onChange={(event) => event.target.value && onChange(event.target.value)} className={`${box} date`} />
        <Calendar aria-hidden="true" size={18} className="pointer-events-none absolute top-4 right-4 text-muted" />
      </span>
    </Field>
  )
}

/** A day with buttons for the ones picked most. original adds a way back to the stored day. */
export function NearDateField({ value, onChange, original }: { value: string; onChange: (value: string) => void; original?: string }) {
  const { t, today } = useLocale()
  const near: [string, string][] = [
    [t('common.today'), today], [t('common.yesterday'), addDays(today, -1)], [t('common.twoDaysAgo'), addDays(today, -2)],
    ...(original ? [[t('common.originalDate'), original] as [string, string]] : []),
  ]
  // The original day may also be today; only one button is lit.
  const active = value === original ? near.length - 1 : near.findIndex(([, day]) => day === value)
  return (
    <div className="flex flex-wrap items-end gap-1.5">
      <div className={`min-w-40 flex-1 ${original ? 'sm:min-w-30 sm:[&_input]:px-2.5 sm:[&_svg]:hidden' : ''}`}><DateField label={t('common.date')} value={value} onChange={onChange} /></div>
      {near.map(([label, day], index) => (
        <button
          key={label} type="button" aria-pressed={index === active} onClick={() => onChange(day)}
          className={`h-13 rounded-[18px] px-2.5 text-sm whitespace-nowrap transition-colors max-sm:flex-1 ${index === active ? 'bg-brand font-semibold text-white' : 'bg-card font-medium hover:bg-soft'}`}
        >
          {label}
        </button>
      ))}
    </div>
  )
}

interface SelectProps {
  label: string
  value: string
  onChange: (value: string) => void
  children: ReactNode
  className?: string
}

/** A native select without a visible label. */
export function Select({ label, value, onChange, children, className = box }: SelectProps) {
  return (
    <span className="relative block min-w-0">
      <select aria-label={label} value={value} onChange={(event) => onChange(event.target.value)} className={`${className} appearance-none truncate pr-10!`}>
        {children}
      </select>
      <ChevronDown aria-hidden="true" size={16} strokeWidth={2.4} className="pointer-events-none absolute top-1/2 right-3.5 -translate-y-1/2 text-muted" />
    </span>
  )
}

/** A labelled native select. */
export function SelectField(props: SelectProps) {
  return (
    <Field label={props.label}>
      <Select {...props} />
    </Field>
  )
}

/** Text of an amount being typed, with its value. */
export interface AmountState {
  text: string
  setText: (text: string) => void
  /** The computed amount, or null while the text is empty, incomplete or too large. */
  value: number | null
  /** What to tell when there is no usable amount above zero. */
  problem: TextKey
  /** The largest number that can be typed. */
  max: number
  /** The amount for the API, or null. */
  amount: string | null
  /** The calculation to store with the amount, or null for a plain number. */
  formula: string | null
}

function typed(amount: string | null | undefined, separators: Separators): string {
  if (!amount) return ''
  return groupDigits(amount.replace('.', separators.decimal), separators)
}

/** The text that names a limit. */
function tooLarge(max: number): TextKey {
  return max === maxAmount ? 'err.amount.OUT_OF_RANGE' : 'err.balance.OUT_OF_RANGE'
}

/** Keeps the text of an amount field. Pass a stored formula to edit it again, and max for a balance. */
export function useAmount(initial?: string | null, formula?: string | null, max = maxAmount): AmountState {
  const { separators } = useLocale()
  const [text, setText] = useState(() => {
    const [amount, rest] = [formula ?? initial, separators.decimal]
    return formula ? groupDigits(formula.replaceAll('.', rest), separators) : typed(amount, separators)
  })
  return useMemo(() => {
    const result = evaluate(text, separators)
    // A calculation can go over the limit even when every number in it is below.
    const over = result !== null && Math.abs(result) > max
    const value = over ? null : result
    return {
      text, setText, value, max,
      problem: over ? tooLarge(max) : text && !value && value !== 0 ? 'err.formula' : 'err.amountRequired',
      amount: value === null ? null : toAmount(value),
      formula: value !== null && isCalculation(text, separators) ? normalize(text, separators) : null,
    }
  }, [text, separators, max])
}

/** An amount that can also be a calculation such as 45,000+20.000. */
export function AmountField({ label, state, large, autoFocus, placeholder = '0' }: { label: string; state: AmountState; large?: boolean; autoFocus?: boolean; placeholder?: string }) {
  const { separators, money, t } = useLocale()
  const ref = useRef<HTMLInputElement>(null)
  const caret = useRef<number | null>(null)
  // Grouping rewrites the text, so the caret is restored by counting the characters
  // after it that are not group separators.
  useLayoutEffect(() => {
    const input = ref.current
    if (!input || caret.current === null) return
    let position = input.value.length
    for (let left = caret.current; left > 0 && position > 0; position--) if (input.value[position - 1] !== separators.group) left--
    input.setSelectionRange(position, position)
    caret.current = null
  }, [state.text, separators])
  return (
    <Field label={label}>
      <span className={`flex items-center gap-3 ${box} ${large ? 'h-16!' : ''} has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-brand`}>
        <input
          ref={ref}
          type="text"
          inputMode="decimal"
          autoComplete="off"
          autoFocus={autoFocus}
          value={state.text}
          placeholder={placeholder}
          onChange={({ target }) => {
            if (exceeds(target.value, separators, state.max)) return showToast({ kind: 'error', text: t(tooLarge(state.max)) })
            const after = target.value.slice(target.selectionStart ?? target.value.length)
            caret.current = [...after].filter((char) => char !== separators.group).length
            state.setText(groupDigits(target.value, separators))
          }}
          className={`min-w-0 flex-1 bg-transparent outline-none placeholder:font-normal placeholder:text-[#71807d] ${large ? 'text-[26px] font-semibold tracking-tight' : ''}`}
        />
        {state.formula && state.value !== null && <span className="font-semibold whitespace-nowrap text-brand">= {money(state.value)}</span>}
      </span>
    </Field>
  )
}
