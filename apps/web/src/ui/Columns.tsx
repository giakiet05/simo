import type { ReactNode } from 'react'

/** A list on the left and the selected item on the right; stacked on small screens. */
export function Columns({ list, detail }: { list: ReactNode; detail: ReactNode }) {
  return (
    <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)]">
      <div className="flex min-w-0 flex-col gap-4 lg:sticky lg:top-4 lg:max-h-[calc(100dvh-2rem)] lg:overflow-y-auto lg:pr-1">{list}</div>
      <div className="min-w-0">{detail}</div>
    </div>
  )
}

/** A selectable line in the left column. */
export function Choice({ selected, onClick, children }: { selected: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button type="button" aria-pressed={selected} onClick={onClick} className={`flex min-h-16 w-full items-center gap-3 rounded-[20px] px-3.5 text-left transition-colors ${selected ? 'bg-soft' : 'hover:bg-soft/60'}`}>
      {children}
    </button>
  )
}
