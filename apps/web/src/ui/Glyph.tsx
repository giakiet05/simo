import icons from '@shared/icons.json'
import { readable, tint } from '../lib/color.ts'

interface Shape {
  kind: string
  tone: string
  d: string
}

const shapes: Record<string, { color: string; shapes: Shape[] }> = icons.icons
const fallback = 'tag'

/** Icons offered by each form, and the colors all of them share: nine hues in three tones. */
export const pickers: Record<'category' | 'wallet' | 'goal', string[]> = icons.pickers
export const palette = icons.palette

interface GlyphProps {
  icon: string | null
  color?: string | null
  size?: number
}

/** Draws a two-tone icon. Unknown names fall back to a tag. */
export function Glyph({ icon, color, size = 20 }: GlyphProps) {
  const item = shapes[icon ?? fallback] ?? shapes[fallback]
  if (!item) return null
  const main = readable(color ?? item.color)
  const tones: Record<string, string> = { main, light: tint(main, 0.45), badge: tint(main, 0.15) }
  return (
    <svg aria-hidden="true" width={size} height={size} viewBox="0 0 24 24" className="shrink-0">
      {item.shapes.map(({ kind, tone, d }) =>
        kind === 'fill' ? (
          <path key={d} d={d} fill={tones[tone]} />
        ) : (
          <path key={d} d={d} fill="none" stroke={tones[tone]} strokeWidth={2.2} strokeLinecap="round" strokeLinejoin="round" />
        ),
      )}
    </svg>
  )
}

/** Draws an icon on its pale rounded tile. */
export function Tile({ icon, color, size = 40 }: GlyphProps) {
  const main = readable(color ?? shapes[icon ?? fallback]?.color ?? '#5F6C78')
  return (
    <span
      className="flex shrink-0 items-center justify-center"
      style={{ width: size, height: size, borderRadius: size * 0.34, background: tint(main, 0.15) }}
    >
      <Glyph icon={icon} color={main} size={size * 0.6} />
    </span>
  )
}

/** Shows a person's initial in a circle. */
export function Initial({ name, color, size = 40 }: { name: string; color: string; size?: number }) {
  return (
    <span
      aria-hidden="true"
      className="flex shrink-0 items-center justify-center rounded-full font-semibold"
      style={{ width: size, height: size, background: tint(color, 0.17), color: readable(color), fontSize: size * 0.38 }}
    >
      {(name.trim().split(/\s+/).at(-1) ?? name).charAt(0).toUpperCase()}
    </span>
  )
}
