import { useQueryClient } from '@tanstack/react-query'
import { Bell, Settings } from 'lucide-react'
import { useCallback, useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { api } from '../../api/client.ts'
import { useCategories, useNotices, useWallets } from '../../api/queries.ts'
import { monthOf } from '../../lib/dates.ts'
import { useLocale } from '../../lib/locale.ts'
import { useDismiss } from '../../ui/dismiss.ts'
import { Tile } from '../../ui/Glyph.tsx'
import { showToast } from '../../ui/toast.ts'
import { TransactionForm } from '../transactions/TransactionForm.tsx'
import { describeNotice, type NoticeView, type StandardNoticeView, type WeekNoticeView } from './noticeText.ts'

/** Bell button in the overview header that opens the proactive notices popover. */
export function NoticeBell() {
  const locale = useLocale()
  const { t, today, money, date } = locale
  const navigate = useNavigate()
  const client = useQueryClient()
  const notices = useNotices()
  const wallets = useWallets()
  const categories = useCategories(monthOf(today))
  const [open, setOpen] = useState(false)
  // Keep a snapshot of unread IDs while the popover is open so dots stay until close (FR-NTC-06).
  const [unreadSnapshot, setUnreadSnapshot] = useState<ReadonlySet<string>>(new Set())
  const [transfer, setTransfer] = useState<{ to: string; amount: string } | null>(null)
  const containerRef = useRef<HTMLDivElement>(null)

  const close = useCallback(() => {
    setOpen(false)
    setUnreadSnapshot(new Set())
  }, [])
  useDismiss(containerRef, open, close)

  const items = notices.data?.items ?? []
  const unread = notices.data?.unread ?? 0

  const toggle = () => {
    if (open) {
      close()
      return
    }
    const snapshot = new Set(items.filter((item) => !item.read).map((item) => item.id))
    setUnreadSnapshot(snapshot)
    setOpen(true)
    const newest = items[0]
    if (unread > 0 && newest) {
      void api.post('/notices/read', { through: newest.id }).then(() => {
        void client.invalidateQueries({ queryKey: ['/notices'] })
      })
    }
  }

  const views = items
    .map((item) => describeNotice(item, locale))
    .filter((item): item is NoticeView => item !== null)
  const todayItems = views.filter((item) => item.createdDay === today)
  const earlierItems = views.filter((item) => item.createdDay !== today)

  const openNotice = (view: NoticeView) => {
    close()
    switch (view.kind) {
      case 'limit_soon':
      case 'limit_over': {
        const exists = (categories.data?.items ?? []).some((cat) => cat.id === view.categoryId)
        if (!exists || !view.categoryId) {
          showToast({ kind: 'error', text: t('err.NOT_FOUND') })
          return
        }
        void navigate(`/categories/${view.categoryId}`)
        return
      }
      case 'short': {
        const exists = (wallets.data?.items ?? []).some((w) => w.id === view.walletId)
        if (!exists || !view.walletId) {
          showToast({ kind: 'error', text: t('err.NOT_FOUND') })
          return
        }
        setTransfer({ to: view.walletId, amount: view.missing ?? '' })
        return
      }
      case 'price':
      case 'regular':
        void navigate('/recurring')
        return
      case 'week':
        void navigate(`/transactions?from=${view.from}&to=${view.to}`)
        return
    }
  }

  return (
    <>
      <div ref={containerRef} className="relative">
        <button
          type="button"
          onClick={toggle}
          aria-label={t(unread > 0 ? 'notices.unread' : 'notices.title')}
          aria-expanded={open}
          className={`flex size-11.5 items-center justify-center rounded-2xl transition-colors ${open ? 'bg-soft text-brand' : 'bg-card text-ink hover:bg-soft'}`}
        >
          <span className="relative flex">
            <Bell aria-hidden="true" size={22} />
            {unread > 0 && (
              <span
                aria-hidden="true"
                className="absolute -top-0.5 right-0 size-2.25 rounded-full border-2 border-card bg-[#FFC94D]"
              />
            )}
          </span>
        </button>

        {open && (
          <section
            role="dialog"
            aria-label={t('notices.title')}
            className="absolute top-14 right-0 z-30 flex max-h-[min(76vh,620px)] w-[420px] max-w-[calc(100vw-32px)] flex-col gap-3 overflow-y-auto rounded-[28px] bg-white p-4.5 shadow-[0_12px_40px_rgba(22,33,31,.22)]"
          >
            <div className="-mr-2 flex items-center justify-between">
              <h2 className="text-base font-semibold">{t('notices.title')}</h2>
              <Link
                to="/settings#notices"
                onClick={close}
                aria-label={t('notices.settings')}
                className="flex size-10 items-center justify-center rounded-xl text-muted hover:bg-soft hover:text-brand"
              >
                <Settings aria-hidden="true" size={20} />
              </Link>
            </div>

            {views.length === 0 ? (
              <div className="flex flex-col items-center gap-3 py-10 text-center">
                <span className="flex size-14 items-center justify-center rounded-2xl bg-soft text-brand">
                  <Bell aria-hidden="true" size={26} />
                </span>
                <p className="font-semibold">{t('notices.none')}</p>
              </div>
            ) : (
              <div className="flex flex-col gap-4">
                {todayItems.length > 0 && (
                  <NoticeGroupSection
                    title={t('notices.today')}
                    items={todayItems}
                    unreadIds={unreadSnapshot}
                    showDate={false}
                    formatDate={date}
                    formatMoney={money}
                    unreadLabel={t('notices.unreadItem')}
                    uncategorizedLabel={t('common.uncategorized')}
                    onSelect={openNotice}
                  />
                )}
                {earlierItems.length > 0 && (
                  <NoticeGroupSection
                    title={t('notices.earlier')}
                    items={earlierItems}
                    unreadIds={unreadSnapshot}
                    showDate
                    formatDate={date}
                    formatMoney={money}
                    unreadLabel={t('notices.unreadItem')}
                    uncategorizedLabel={t('common.uncategorized')}
                    onSelect={openNotice}
                  />
                )}
              </div>
            )}
          </section>
        )}
      </div>

      {transfer && (
        <TransactionForm
          transferTo={transfer.to}
          transferAmount={transfer.amount}
          onClose={() => setTransfer(null)}
        />
      )}
    </>
  )
}

interface NoticeGroupSectionProps {
  title: string
  items: NoticeView[]
  unreadIds: ReadonlySet<string>
  showDate: boolean
  formatDate: (day: string) => string
  formatMoney: (amount: string) => string
  unreadLabel: string
  uncategorizedLabel: string
  onSelect: (view: NoticeView) => void
}

function NoticeGroupSection({
  title, items, unreadIds, showDate, formatDate, formatMoney, unreadLabel, uncategorizedLabel, onSelect,
}: NoticeGroupSectionProps) {
  const rows = items.filter((item): item is StandardNoticeView => item.type === 'row')
  const weeks = items.filter((item): item is WeekNoticeView => item.type === 'week')
  return (
    <section className="flex flex-col gap-2">
      <h3 className="text-sm font-semibold">{title}</h3>
      {rows.length > 0 && (
        <div className="flex flex-col divide-y divide-line rounded-3xl bg-card px-4 py-0.5">
          {rows.map((item) => {
            const isUnread = unreadIds.has(item.id)
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => onSelect(item)}
                className="-mx-2 flex min-h-17 items-center gap-3 rounded-2xl px-2 py-2.5 text-left transition-colors hover:bg-soft/70"
              >
                <Tile icon={item.icon} color={item.color} size={40} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-semibold">{item.title}</span>
                  <span className="block text-[13px] leading-snug text-muted">{item.detail}</span>
                </span>
                {isUnread ? (
                  <span aria-label={unreadLabel} className="size-2.25 flex-none rounded-full bg-brand" />
                ) : showDate ? (
                  <span className="flex-none text-xs text-muted">{formatDate(item.createdDay)}</span>
                ) : null}
              </button>
            )
          })}
        </div>
      )}
      {weeks.map((week) => {
        const isUnread = unreadIds.has(week.id)
        return (
          <button
            key={week.id}
            type="button"
            onClick={() => onSelect(week)}
            className="flex flex-col gap-1.5 rounded-3xl border border-line p-4 text-left transition-colors hover:bg-card"
          >
            <span className="flex items-center justify-between gap-2 font-semibold">
              <span>{week.title}</span>
              {isUnread ? (
                <span aria-label={unreadLabel} className="size-2.25 flex-none rounded-full bg-brand" />
              ) : showDate ? (
                <span className="text-xs font-normal text-muted">{formatDate(week.createdDay)}</span>
              ) : null}
            </span>
            <span className="block pt-0.5">
              <span className="block text-[22px] leading-tight font-semibold">{week.spent}</span>
              {week.comparison && (
                <span className={`block text-[13px] font-medium ${week.comparisonLess ? 'text-income' : 'text-muted'}`}>
                  {week.comparison}
                </span>
              )}
            </span>
            {week.top.length > 0 && (
              <span className="mt-1 flex flex-col gap-1">
                {week.top.map((cat, idx) => (
                  // oxlint-disable-next-line react/no-array-index-key -- fixed top-3 snapshot
                  <span key={cat.category_id ?? idx} className="flex min-h-9 items-center gap-2.5 text-[13.5px]">
                    <Tile icon={cat.icon} color={cat.color} size={28} />
                    <span className="min-w-0 flex-1 truncate">{cat.name ?? uncategorizedLabel}</span>
                    <span className="font-medium whitespace-nowrap">{formatMoney(cat.total)}</span>
                  </span>
                ))}
              </span>
            )}
          </button>
        )
      })}
    </section>
  )
}
