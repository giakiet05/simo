import {
  ChartNoAxesColumn, House, List, Menu, PanelLeftClose, PanelLeftOpen, Plus, Repeat, Settings, Sparkles, Tag, Target, User, Wallet, WifiOff, X, type LucideIcon,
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

function Links({ items, collapsed, onPick }: { items: Item[]; collapsed: boolean; onPick: () => void }) {
  const { t } = useLocale()
  return items.map(([path, label, Icon]) => (
    <NavLink
      key={path}
      to={path}
      end={path === '/'}
      title={collapsed ? t(label) : undefined}
      onClick={onPick}
      className={({ isActive }) =>
        `flex min-h-10 items-center gap-3 rounded-xl px-3 text-sm transition-colors ${collapsed ? 'lg:justify-center lg:px-0' : ''} ${isActive ? 'bg-soft font-semibold text-brand' : 'font-medium hover:bg-card'}`
      }
    >
      <Icon aria-hidden="true" size={19} strokeWidth={2} className="shrink-0" />
      <span className={collapsed ? 'lg:hidden' : ''}>{t(label)}</span>
    </NavLink>
  ))
}

const sidebarKey = 'simo.sidebarCollapsed'

/** The frame of every page: navigation on the side, or behind a menu on small screens. */
export function Shell() {
  const { t } = useLocale()
  const [open, setOpen] = useState(false)
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem(sidebarKey) === '1')
  const [adding, setAdding] = useState(false)
  const { pathname } = useLocation()
  useLiveUpdates()
  // Loaded early so the form has its wallets even when the connection drops.
  useChoices()
  const close = () => setOpen(false)
  const toggleSidebar = () => {
    const next = !collapsed
    localStorage.setItem(sidebarKey, next ? '1' : '0')
    setCollapsed(next)
  }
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
        className={`${open ? 'flex' : 'hidden'} fixed inset-x-0 top-15 bottom-0 z-10 flex-col gap-3 overflow-y-auto bg-white px-3 py-4 lg:sticky lg:top-0 lg:flex lg:h-dvh lg:shrink-0 lg:border-r lg:border-line lg:py-4 lg:transition-[width] lg:duration-200 ${collapsed ? 'lg:w-16 lg:px-2' : 'lg:w-52'}`}
      >
        <div className={`hidden items-center lg:flex ${collapsed ? 'flex-col gap-2' : 'justify-between px-1.5'}`}>
          <span className="flex items-center gap-2 text-lg font-semibold">
            <Logo size={28} />
            <span className={collapsed ? 'hidden' : ''}>Simo</span>
          </span>
          <button
            type="button"
            aria-label={collapsed ? t('nav.menu') : t('common.close')}
            onClick={toggleSidebar}
            className="flex size-8 items-center justify-center rounded-lg text-muted hover:bg-card hover:text-ink"
          >
            {collapsed ? <PanelLeftOpen aria-hidden="true" size={17} /> : <PanelLeftClose aria-hidden="true" size={17} />}
          </button>
        </div>
        <Button size="medium" icon={Plus} onClick={() => setAdding(true)} className={collapsed ? 'lg:px-0! lg:[&>span]:hidden' : ''}>
          <span className={collapsed ? 'lg:hidden' : ''}>{t('tx.add')}</span>
        </Button>
        <nav aria-label="Simo" className="flex flex-1 flex-col gap-0.5">
          <Links items={main} collapsed={collapsed} onPick={close} />
          <span className={`mt-3 mb-1 px-3 text-[11px] font-medium uppercase tracking-wide text-muted ${collapsed ? 'lg:hidden' : ''}`}>{t('nav.manage')}</span>
          <Links items={manage} collapsed={collapsed} onPick={close} />
          <span className="flex-1" />
          <Links items={[['/settings', 'nav.settings', Settings]]} collapsed={collapsed} onPick={close} />
        </nav>
      </aside>
      <main className="mx-auto w-full max-w-[1680px] min-w-0 flex-1 p-4 pb-12 sm:p-5 lg:px-6 lg:py-4">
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

