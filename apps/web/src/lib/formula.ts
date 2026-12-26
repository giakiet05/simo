/** Separators used when typing and showing numbers. */
export interface Separators {
  group: string
  decimal: string
}

const operators: Record<string, string> = { '×': '*', x: '*', X: '*', '÷': '/', ':': '/', '−': '-', '–': '-' }

/** Turns typed text into plain digits, dots and + - * / characters. */
export function normalize(text: string, { group, decimal }: Separators): string {
  let result = ''
  for (const char of text) {
    if (char === group || /\s/.test(char)) continue
    result += char === decimal ? '.' : (operators[char] ?? char)
  }
  return result
}

/**
 * Computes an amount expression such as "45,000+20,000".
 * @returns the value rounded to cents, or null when the text is not a valid expression.
 */
export function evaluate(text: string, separators: Separators): number | null {
  const source = normalize(text, separators)
  const tokens = source.match(/\d+(?:\.\d+)?|\.\d+|[+\-*/]/g)
  if (!tokens || tokens.join('') !== source) return null
  let total = 0
  let term: number | null = null
  let sign = 1
  let operator = ''
  for (const [index, token] of tokens.entries()) {
    if (/[+\-*/]/.test(token)) {
      if (operator || (term === null && !(index === 0 && token === '-'))) return null
      if (token === '+' || token === '-') {
        total += sign * (term ?? 0)
        term = null
        sign = token === '-' ? -1 : 1
      } else {
        operator = token
      }
      continue
    }
    const value = Number(token)
    if (term === null) term = value
    else if (operator === '*') term *= value
    else if (operator === '/') term /= value
    else return null
    operator = ''
  }
  if (term === null || operator) return null
  const result = Math.round((total + sign * term) * 100) / 100
  return Number.isFinite(result) ? result : null
}

/** Reports whether the text holds a calculation and not just one number. */
export function isCalculation(text: string, separators: Separators): boolean {
  return /[+\-*/]/.test(normalize(text, separators).slice(1))
}

/** Adds group separators to every number in the text while the user types. */
export function groupDigits(text: string, separators: Separators): string {
  const pretty: Record<string, string> = { '*': '×', '/': '÷' }
  return normalize(text, separators)
    .replace(/[^\d.+\-*/]/g, '')
    .replace(/(\d+)(\.\d*)?/g, (_, whole: string, fraction?: string) => {
      const digits = whole.replace(/^0+(?=\d)/, '').replace(/\B(?=(\d{3})+(?!\d))/g, separators.group)
      return digits + (fraction === undefined ? '' : separators.decimal + fraction.slice(1, 3))
    })
    .replace(/[*/]/g, (char) => pretty[char] ?? char)
}

/** The largest amount of one record. The server allows the same. */
export const maxAmount = 999_999_999

/** The largest balance or goal, which can be the sum of many records. */
export const maxBalance = 999_999_999_999

/** Reports whether any number written in the text is above max. */
export function exceeds(text: string, separators: Separators, max: number): boolean {
  return (normalize(text, separators).match(/\d+(?:\.\d+)?/g) ?? []).some((part) => Number(part) > max)
}

/** Writes a number the way the API expects amounts. */
export function toAmount(value: number): string {
  return value.toFixed(2).replace(/\.00$/, '')
}
