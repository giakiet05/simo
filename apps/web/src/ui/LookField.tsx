import { Check } from 'lucide-react'
import type { ReactNode } from 'react'
import type { Look } from '../api/types.ts'
import { useLocale } from '../lib/locale.ts'
import { tint } from '../lib/color.ts'
import { TextField } from './fields.tsx'
import { Glyph, palette, pickers, Tile } from './Glyph.tsx'

interface NameFieldProps {
  label: string
  value: string
  onChange: (value: string) => void
  placeholder?: string
  look: Look
}

/** The name of something next to how it will look. */
export function NameField({ look, ...field }: NameFieldProps) {
  return (
    <div className="flex items-end gap-2.5">
      <Tile {...look} size={52} />
      <div className="min-w-0 flex-1"><TextField {...field} maxLength={60} /></div>
    </div>
  )
}

/** Picks a color and an icon right in the form. form decides which icons fit. */
export function LookFields({ form, value, onChange }: { form: keyof typeof pickers; value: Look; onChange: (look: Look) => void }) {
  const { t } = useLocale()
  const chosen = value.color.toUpperCase()
  return (
    <>
      <Group label={t('look.color')} className="grid-cols-9 justify-items-center gap-y-1.5">
        {palette.map((color) => (
          <button key={color} type="button" aria-label={color} aria-pressed={color === chosen} onClick={() => onChange({ ...value, color })} className="flex h-9 w-full items-center justify-center rounded-full">
            <span
              className="flex size-7 items-center justify-center rounded-full text-white"
              style={{ background: color, boxShadow: color === chosen ? `0 0 0 2.5px #fff, 0 0 0 5px ${color}` : undefined }}
            >
              {color === chosen && <Check aria-hidden="true" size={15} strokeWidth={3} />}
            </span>
          </button>
        ))}
      </Group>
      <Group label={t('common.icon')} className="grid-cols-6 gap-1.5 sm:grid-cols-10">
        {/* An old icon that is no longer offered stays available where it is used. */}
        {(pickers[form].includes(value.icon) ? pickers[form] : [value.icon, ...pickers[form]]).map((icon) => {
          const active = icon === value.icon
          return (
            <button
              key={icon}
              type="button"
              aria-label={icon}
              aria-pressed={active}
              onClick={() => onChange({ ...value, icon })}
              className="flex h-11 items-center justify-center rounded-[14px] border-2 border-transparent bg-card hover:bg-soft sm:h-9.5"
              style={active ? { borderColor: value.color, background: tint(value.color, 0.15) } : undefined}
            >
              <Glyph icon={icon} color={active ? value.color : '#5F6C78'} size={22} />
            </button>
          )
        })}
      </Group>
    </>
  )
}

function Group({ label, className, children }: { label: string; className: string; children: ReactNode }) {
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-1.5 text-sm text-muted">
      <span>{label}</span>
      <div className={`grid ${className}`}>{children}</div>
    </div>
  )
}
