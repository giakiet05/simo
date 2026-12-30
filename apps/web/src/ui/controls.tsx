import { Minus, Pencil, Plus, Trash2, type LucideIcon } from 'lucide-react'
import type { ComponentProps, ReactNode } from 'react'

const kinds = {
  primary: 'bg-brand text-white hover:bg-brand-dark',
  soft: 'bg-soft text-brand hover:bg-track',
  danger: 'bg-danger-soft text-warn hover:bg-[#f6d9cd]',
  plain: 'bg-card text-ink hover:bg-soft',
}

const sizes = { large: 'min-h-13 px-5 text-base', medium: 'min-h-11 px-4 text-sm' }

interface ButtonProps extends ComponentProps<'button'> {
  kind?: keyof typeof kinds
  size?: keyof typeof sizes
  icon?: LucideIcon
}

/** A rounded button. Defaults to type="button" so it never submits by accident. */
export function Button({ kind = 'primary', size = 'medium', icon: Icon, className = '', children, ...rest }: ButtonProps) {
  return (
    <button
      type="button"
      className={`flex items-center justify-center gap-2 rounded-[18px] font-semibold whitespace-nowrap transition-colors disabled:opacity-45 ${kinds[kind]} ${sizes[size]} ${className}`}
      {...rest}
    >
      {Icon && <Icon aria-hidden="true" size={size === 'large' ? 20 : 17} strokeWidth={2.2} className="shrink-0" />}
      {children}
    </button>
  )
}

interface IconButtonProps extends ComponentProps<'button'> {
  icon: LucideIcon
  label: string
  size?: number
}

/** A square button with only an icon; label is read by screen readers. */
export function IconButton({ icon: Icon, label, size = 20, className = '', ...rest }: IconButtonProps) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      className={`flex size-11 shrink-0 items-center justify-center rounded-2xl transition-colors hover:bg-soft disabled:opacity-40 disabled:hover:bg-transparent ${className}`}
      {...rest}
    >
      <Icon aria-hidden="true" size={size} strokeWidth={2} />
    </button>
  )
}

/** The edit button used in every detail panel. */
export function EditButton(props: Omit<IconButtonProps, 'icon'>) {
  return <IconButton icon={Pencil} size={18} {...props} />
}

/** The delete button of every detail panel. The question that follows wears the red. */
export function DeleteButton(props: Omit<IconButtonProps, 'icon'>) {
  return <IconButton icon={Trash2} size={18} {...props} />
}

interface SegmentedProps<T extends string> {
  label: string
  options: readonly { value: T; label: string }[]
  value: T
  onChange: (value: T) => void
  className?: string
}

/** A row of exclusive choices. */
export function Segmented<T extends string>({ label, options, value, onChange, className = 'bg-card' }: SegmentedProps<T>) {
  const crowded = options.length >= 4
  return (
    <div role="group" aria-label={label} className={`flex rounded-2xl p-0.5 ${className}`}>
      {options.map((option) => {
        const selected = option.value === value
        return (
          <button
            key={option.value}
            type="button"
            aria-pressed={selected}
            onClick={() => onChange(option.value)}
            className={`min-h-11 flex-1 rounded-[14px] px-2 py-1.5 text-center leading-tight transition-colors ${crowded ? 'text-[13px] sm:text-sm' : 'text-sm'} ${selected ? 'bg-brand font-semibold text-white' : 'font-medium hover:bg-soft'}`}
          >
            {option.label}
          </button>
        )
      })}
    </div>
  )
}

/** An on and off switch. */
export function Switch({ label, checked, onChange, disabled }: { label: string; checked: boolean; onChange: (checked: boolean) => void; disabled?: boolean }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className="flex h-11 w-13 shrink-0 items-center"
    >
      <span className={`relative block h-7.5 w-13 rounded-full transition-colors ${checked ? 'bg-brand' : 'bg-[#8c9a98]'}`}>
        <span className={`absolute top-0.75 size-6 rounded-full bg-white transition-[left] ${checked ? 'left-6.25' : 'left-0.75'}`} />
      </span>
    </button>
  )
}

/** A labelled switch on its own row. */
export function SwitchRow(props: ComponentProps<typeof Switch>) {
  return (
    <div className="flex min-h-13 items-center justify-between gap-3">
      <span className="font-medium">{props.label}</span>
      <Switch {...props} />
    </div>
  )
}

/** Steps a small whole number up and down. */
export function Stepper({ label, text, value, min, max, onChange, decrease, increase }: {
  label: string
  text: string
  value: number
  min: number
  max: number
  onChange: (value: number) => void
  decrease: string
  increase: string
}) {
  return (
    <div className="flex min-h-13 items-center justify-between rounded-[18px] bg-card pr-1 pl-4">
      <span className="text-muted">{label}</span>
      <span className="flex items-center gap-2">
        <IconButton icon={Minus} label={decrease} size={17} disabled={value <= min} onClick={() => onChange(value - 1)} className="text-brand" />
        <span aria-live="polite" className="min-w-16 text-center text-sm font-semibold">{text}</span>
        <IconButton icon={Plus} label={increase} size={17} disabled={value >= max} onClick={() => onChange(value + 1)} className="bg-soft text-brand" />
      </span>
    </div>
  )
}

/** A thin bar; extra marks the part over a limit. */
export function Progress({ percent, height = 8, color = 'bg-brand', track = 'bg-track' }: { percent: number; height?: number; color?: string; track?: string }) {
  return (
    <span className={`block overflow-hidden rounded-full ${track}`} style={{ height }}>
      <span className={`block h-full rounded-full ${color}`} style={{ width: `${Math.min(100, Math.max(0, percent))}%` }} />
    </span>
  )
}

/** A ring with a percentage; previous draws the part gained by the last change. */
export function Ring({ percent, size = 128, previous }: { percent: number; size?: number; previous?: number }) {
  const width = size * 0.1
  const radius = (size - width) / 2
  const length = 2 * Math.PI * radius
  const arc = (value: number, className: string) =>
    value > 0 && (
      <circle
        cx={size / 2} cy={size / 2} r={radius} fill="none" strokeWidth={width} strokeLinecap="round" className={className}
        strokeDasharray={`${(length * Math.min(100, value)) / 100} ${length}`} transform={`rotate(-90 ${size / 2} ${size / 2})`}
      />
    )
  return (
    <span className="relative flex shrink-0 items-center justify-center" style={{ width: size, height: size }}>
      <svg aria-hidden="true" width={size} height={size} className="absolute inset-0">
        <circle cx={size / 2} cy={size / 2} r={radius} fill="none" strokeWidth={width} className="stroke-track" />
        {previous !== undefined && arc(percent, 'stroke-accent')}
        {arc(previous ?? percent, 'stroke-brand')}
      </svg>
      <span className="font-semibold" style={{ fontSize: size * 0.2 }}>{Math.floor(percent)}%</span>
    </span>
  )
}

/** A white-on-teal summary panel at the top of a page. */
export function Hero({ label, value, side, children }: { label: string; value: ReactNode; side?: { label: string; value: ReactNode }[]; children?: ReactNode }) {
  return (
    <section className="rounded-[28px] bg-brand px-6 py-5 text-white">
      <div className="flex flex-wrap items-end justify-between gap-x-10 gap-y-3">
        <div>
          <div className="text-sm">{label}</div>
          <div className="text-[34px] leading-tight font-semibold tracking-tight">{value}</div>
        </div>
        {side && (
          <div className="flex flex-wrap gap-x-10 gap-y-2">
            {side.map((item) => (
              <div key={item.label}>
                <div className="text-sm">{item.label}</div>
                <div className="text-lg font-semibold">{item.value}</div>
              </div>
            ))}
          </div>
        )}
      </div>
      {children}
    </section>
  )
}
