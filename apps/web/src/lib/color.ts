type RGB = [number, number, number]

const parse = (hex: string): RGB => [1, 3, 5].map((start) => parseInt(hex.slice(start, start + 2), 16)) as RGB
const format = (color: RGB): string => `#${color.map((part) => Math.round(part).toString(16).padStart(2, '0')).join('')}`.toUpperCase()

/** Mixes a color with white; amount 1 keeps the color. */
export function tint(hex: string, amount: number): string {
  return format(parse(hex).map((part) => part * amount + 255 * (1 - amount)) as RGB)
}

function luminance(hex: string): number {
  const [red, green, blue] = parse(hex).map((part) => {
    const value = part / 255
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
  }) as RGB
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue
}

/** Darkens a very light color until it stays readable on its own pale tile. */
export function readable(hex: string): string {
  const background = luminance(tint(hex, 0.15)) + 0.05
  let color = parse(hex)
  while (background / (luminance(format(color)) + 0.05) < 3) color = color.map((part) => part * 0.94) as RGB
  return format(color)
}

const people = ['#5F6C78', '#0B6F67', '#2469D6', '#7650B8', '#B4552D', '#1F9254', '#B02A9A']

/** Picks a stable color for a person's initial. */
export function personColor(name: string): string {
  let sum = 0
  for (const char of name) sum += char.codePointAt(0) ?? 0
  return people[sum % people.length] ?? '#5F6C78'
}

/** Class of an amount: income is green, refunds are blue, expenses are red, money that only moves has no color. */
export function kindClass(kind: string): string {
  return kind === 'income' ? 'text-income' : kind === 'refund' ? 'text-refund' : kind === 'expense' ? 'text-expense' : ''
}

/** Class of an amount with a direction: green for money coming in or owed to the user, red for the opposite. */
export function signClass(amount: string | number): string {
  return Number(amount) > 0 ? 'text-income' : Number(amount) < 0 ? 'text-expense' : ''
}

/**
 * Shrinks an amount by its digits, so that it leaves room for the words next to it: full
 * size up to 7 digits, a little smaller up to 9, and smallest from 10.
 */
export function amountSize(text: string): string {
  const digits = text.replace(/\D/g, '').length
  return digits <= 7 ? '' : digits <= 9 ? 'text-[0.93em]' : 'text-[0.86em]'
}
