import {
  ChartNoAxesColumn, House, List, Menu, Plus, Repeat, Settings, Sparkles, Tag, Target, User, Wallet, WifiOff, X, type LucideIcon,
} from 'lucide-react'
import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router'
import { connection } from '../../api/client.ts'
import { useLiveUpdates, useOffline } from '../../api/live.ts'
import { useLocale, type TextKey } from '../../lib/locale.ts'
import { Button, IconButton } from '../../ui/controls.tsx'
import { Logo } from '../../ui/Logo.tsx'
import { useChoices } from '../../ui/options.tsx'
import { TransactionForm } from '../transactions/TransactionForm.tsx'

type Item = [path: string, label: TextKey, icon: LucideIcon]

const main: Item[] = [
  ['/', 'nav.overview', House],
  ['/assistant', 'nav.assistant', Sparkles],
  ['/transactions', 'nav.transactions', List],
  ['/stats', 'nav.stats', ChartNoAxesColumn],
]
const manage: Item[] = [
  ['/wallets', 'nav.wallets', Wallet],
  ['/categories', 'nav.categories', Tag],
  ['/goals', 'nav.goals', Target],
  ['/recurring', 'nav.recurring', Repeat],
  ['/debts', 'nav.debts', User],
]

function Links({ items, onPick }: { items: Item[]; onPick: () => void }) {
  const { t } = useLocale()
  return items.map(([path, label, Icon]) => (
    <NavLink
      key={path}
      to={path}
      end={path === '/'}
      onClick={onPick}
      className={({ isActive }) =>
        `flex min-h-11 items-center gap-3 rounded-2xl px-3.5 transition-colors ${isActive ? 'bg-soft font-semibold text-brand' : 'font-medium hover:bg-card'}`
      }
    >
      <Icon aria-hidden="true" size={20} strokeWidth={2} />
      {t(label)}
    </NavLink>
  ))
}

/** The frame of every page: navigation on the side, or behind a menu on small screens. */
export function Shell() {
  const { t } = useLocale()
  const [open, setOpen] = useState(false)
  const [adding, setAdding] = useState(false)
  const { pathname } = useLocation()
  useLiveUpdates()
  // Loaded early so the form has its wallets even when the connection drops.
  useChoices()
  const close = () => setOpen(false)
  return (
    <div className="min-h-dvh lg:flex">
      <div className="sticky top-0 z-20 flex items-center justify-between border-b border-line bg-white px-4 py-2 lg:hidden">
        <span className="flex items-center gap-2.5 text-xl font-semibold"><Logo /> Simo</span>
        <span className="flex">
          <IconButton icon={Plus} label={t('tx.add')} onClick={() => setAdding(true)} />
          <IconButton icon={open ? X : Menu} label={open ? t('common.close') : t('nav.menu')} aria-expanded={open} onClick={() => setOpen(!open)} />
        </span>
      </div>
      <aside
        className={`${open ? 'flex' : 'hidden'} fixed inset-x-0 top-15 bottom-0 z-10 flex-col gap-4 overflow-y-auto bg-white px-4 py-4 lg:sticky lg:top-0 lg:flex lg:h-dvh lg:w-55 lg:shrink-0 lg:border-r lg:border-line lg:py-6`}
      >
        <span className="hidden items-center gap-2.5 px-2.5 text-xl font-semibold lg:flex"><Logo /> Simo</span>
        <Button size="large" icon={Plus} onClick={() => setAdding(true)}>{t('tx.add')}</Button>
        <nav aria-label="Simo" className="flex flex-1 flex-col">
          <Links items={main} onPick={close} />
          <span className="mt-3 mb-1 px-3.5 text-sm text-muted">{t('nav.manage')}</span>
          <Links items={manage} onPick={close} />
          <span className="flex-1" />
          <Links items={[['/settings', 'nav.settings', Settings]]} onPick={close} />
        </nav>
      </aside>
      <main className="mx-auto w-full max-w-280 min-w-0 flex-1 p-4 pb-16 sm:p-6 lg:px-9 lg:py-6">
        <OfflineBanner />
        <Outlet key={pathname.split('/')[1]} />
      </main>
      {adding && <TransactionForm onClose={() => setAdding(false)} />}
    </div>
  )
}

/** Says that numbers may be old. Changes fail with their own message meanwhile. */
function OfflineBanner() {
  const { t, time } = useLocale()
  const offline = useOffline()
  const client = useQueryClient()
  if (!offline) return null
  return (
    <div role="alert" className="mb-5 flex min-h-14 items-center gap-3 rounded-[20px] bg-error py-2 pr-2 pl-4 text-white">
      <WifiOff aria-hidden="true" size={22} />
      <span className="flex-1 leading-snug">
        <span className="block font-semibold">{t('net.offline')}</span>
        <span className="text-[13px]">{t('net.asOf', { time: time(connection.loadedAt) })}</span>
      </span>
      <button type="button" className="min-h-11 rounded-2xl bg-white px-4 text-sm font-semibold text-error" onClick={() => client.refetchQueries({ type: 'active' })}>
        {t('common.retry')}
      </button>
    </div>
  )
}

