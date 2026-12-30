import { useQuery } from '@tanstack/react-query'
import { ArrowLeftRight, Plus, Scale } from 'lucide-react'
import { useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import { api } from '../../api/client.ts'
import { useMovements, useWallet, useWallets } from '../../api/queries.ts'
import type { Adjustment, Movement, Transaction, Transfer, Wallet } from '../../api/types.ts'
import { useAction } from '../../lib/action.ts'
import { amountSize, kindClass, signClass } from '../../lib/color.ts'
import { monthOf } from '../../lib/dates.ts'
import { useLocale, type Locale } from '../../lib/locale.ts'
import { Choice, Columns } from '../../ui/Columns.tsx'
import { ask } from '../../ui/confirm.ts'
import { Button, DeleteButton, EditButton, Hero } from '../../ui/controls.tsx'
import { Tile } from '../../ui/Glyph.tsx'
import { Card, Empty, Fact, Load, PageHeader, Panel, Row } from '../../ui/layout.tsx'
import { Modal } from '../../ui/Modal.tsx'
import { LoadMore } from '../transactions/TransactionsPage.tsx'
import { TransactionForm } from '../transactions/TransactionForm.tsx'
import { AdjustForm } from './AdjustForm.tsx'
import { WalletForm } from './WalletForm.tsx'

type Open = 'add' | 'record' | 'edit' | 'transfer' | 'transferFrom' | 'adjust' | null

/** Wallets on the left, the selected one with its history on the right. */
export function WalletsPage() {
  const { t, money } = useLocale()
  const navigate = useNavigate()
  const { id } = useParams()
  const wallets = useWallets()
  const [open, setOpen] = useState<Open>(null)
  const items = wallets.data?.items ?? []
  const selected = items.find((wallet) => wallet.id === id) ?? items[0]
  const close = () => setOpen(null)
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={t('nav.wallets')}>
        {items.length > 1 && <Button kind="soft" icon={ArrowLeftRight} onClick={() => setOpen('transfer')}>{t('transfer.title')}</Button>}
        <Button icon={Plus} onClick={() => setOpen('add')}>{t('wallet.add')}</Button>
      </PageHeader>
      <Load query={wallets} heights={[112, 320]}>
        {(data) => (
          <>
            <Hero label={t('wallet.total')} value={money(data.total_assets)} />
            {selected ? (
              <Columns
                list={
                  <Card className="p-1.5">
                    {data.items.map((wallet) => (
                      <Choice key={wallet.id} selected={wallet.id === selected.id} onClick={() => navigate(`/wallets/${wallet.id}`)}>
                        <Tile icon={wallet.icon} color={wallet.color} />
                        <span className="min-w-0 flex-1">
                          <span className="flex items-center gap-2">
                            <span className="truncate font-medium">{wallet.name}</span>
                            {wallet.is_default && <DefaultBadge className="bg-white" />}
                          </span>
                          {wallet.exclude_from_total && <span className="text-[13px] text-muted">{t('wallet.excluded')}</span>}
                        </span>
                        <span className={`font-semibold whitespace-nowrap ${amountSize(money(wallet.balance))}`}>{money(wallet.balance)}</span>
                      </Choice>
                    ))}
                  </Card>
                }
                detail={<WalletPanel key={selected.id} wallet={selected} canTransfer={data.items.length > 1} onOpen={setOpen} />}
              />
            ) : (
              <Empty text={t('wallet.none')}><Button icon={Plus} onClick={() => setOpen('add')}>{t('wallet.add')}</Button></Empty>
            )}
          </>
        )}
      </Load>
      {open === 'add' && <WalletForm starter={items.length === 0} onClose={close} />}
      {open === 'edit' && selected && <WalletForm wallet={selected} onClose={close} />}
      {open === 'transfer' && <TransactionForm transferFrom="" onClose={close} />}
      {open === 'transferFrom' && <TransactionForm transferFrom={selected?.id ?? ''} onClose={close} />}
      {open === 'record' && selected && <TransactionForm preset={{ wallet_id: selected.id }} onClose={close} />}
      {open === 'adjust' && selected && <AdjustForm key={selected.balance} wallet={selected} onClose={close} />}
    </div>
  )
}

/** Marks the wallet the forms preselect. `className` picks the background. */
function DefaultBadge({ className }: { className: string }) {
  const { t } = useLocale()
  return <span className={`rounded-lg px-1.5 py-0.5 text-[11px] font-semibold whitespace-nowrap text-brand ${className}`}>{t('common.default')}</span>
}

function WalletPanel({ wallet, canTransfer, onOpen }: { wallet: Wallet; canTransfer: boolean; onOpen: (open: Open) => void }) {
  const locale = useLocale()
  const { t, money, flow, relative, monthInline, today } = locale
  const navigate = useNavigate()
  const { run } = useAction()
  const month = monthOf(today)
  const detail = useWallet(wallet.id, month).data
  const history = useMovements(wallet.id)
  const [viewing, setViewing] = useState<Movement | null>(null)
  const remove = async () => {
    if (!(await ask({ title: t('wallet.deleteAsk', { name: wallet.name }), text: t('wallet.deleteText'), yes: t('common.delete') }))) return
    if (await run(() => api.delete(`/wallets/${wallet.id}`), { done: t('wallet.deleted') })) navigate('/wallets')
  }
  return (
    <Panel>
      <div className="flex items-center gap-3">
        <Tile icon={wallet.icon} color={wallet.color} size={42} />
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <h2 className="truncate text-lg font-semibold">{wallet.name}</h2>
          {wallet.is_default && <DefaultBadge className="bg-soft" />}
        </div>
        <EditButton label={t('wallet.edit')} onClick={() => onOpen('edit')} />
        <DeleteButton label={t('common.delete')} onClick={remove} />
      </div>
      <div className="mt-4 text-sm text-muted">{t('wallet.balance')}</div>
      <div className="text-[28px] leading-tight font-semibold tracking-tight">{money(wallet.balance)}</div>
      <div className="mt-3 flex flex-wrap gap-x-10 gap-y-2">
        <Fact label={t('wallet.inflow', { month: monthInline(month) })} className="text-income">{flow('income', detail?.inflow ?? 0)}</Fact>
        <Fact label={t('wallet.outflow', { month: monthInline(month) })} className="text-expense">{flow('expense', detail?.outflow ?? 0)}</Fact>
      </div>
      <div className="mt-4 flex flex-wrap gap-2.5 *:flex-1">
        <Button size="large" icon={Plus} onClick={() => onOpen('record')}>{t('tx.add')}</Button>
        {canTransfer && <Button kind="soft" size="large" icon={ArrowLeftRight} onClick={() => onOpen('transferFrom')}>{t('transfer.title')}</Button>}
        <Button kind="soft" size="large" icon={Scale} onClick={() => onOpen('adjust')}>{t('adjust.title')}</Button>
      </div>
      <h3 className="mt-5 mb-1 font-semibold">{t('common.history')}</h3>
      <Load query={{ ...history, data: history.data?.pages.flatMap((page) => page.data.items) }} heights={[240]}>
        {(items) =>
          items.length === 0 ? <Empty text={t('common.empty')} /> : (
            <div className="lg:max-h-[calc(100dvh-24rem)] lg:min-h-60 lg:overflow-y-auto lg:pr-2">
              {items.map((item) => (
                <Row
                  key={`${item.source}${item.source_id}`}
                  icon={<Tile {...movementLook(item)} />}
                  title={movementTitle(item, locale)}
                  detail={relative(item.occurred_on)}
                  {...movementAmount(item, locale)}
                  onClick={() => (item.source.startsWith('debt') ? navigate('/debts') : setViewing(item))}
                />
              ))}
              <LoadMore query={history} />
            </div>
          )
        }
      </Load>
      {viewing && <MovementDialog movement={viewing} onClose={() => setViewing(null)} />}
    </Panel>
  )
}

/** Only income, spending and refunds have a sign and a color; the title says where other money went. */
function movementAmount({ source, delta }: Movement, { money, signed }: Locale) {
  if (source === 'income' || source === 'expense' || source === 'refund') return { amount: signed(delta), amountClass: kindClass(source) }
  return { amount: money(Math.abs(Number(delta))) }
}

/** Picks an icon for a line of wallet history. */
function movementLook(item: Movement) {
  if (item.source === 'income' || item.source === 'expense' || item.source === 'refund') return { icon: item.category_icon, color: item.category_color }
  if (item.source.startsWith('transfer')) return { icon: 'transfer', color: null }
  if (item.source.startsWith('debt')) return { icon: 'money', color: '#5F6C78' }
  return { icon: 'wallet', color: '#0B6F67' }
}

/** Describes a line of wallet history. */
function movementTitle({ source, title, note, delta }: Movement, { t }: Locale): string {
  const name = title ?? ''
  switch (source) {
    case 'income':
    case 'expense': return note || name || t('common.uncategorized')
    case 'refund': return note || `${t('common.refund')} · ${name || t('common.uncategorized')}`
    case 'transfer_out': return t('move.transferOut', { name })
    case 'transfer_in': return t('move.transferIn', { name })
    case 'adjustment': return note || t(Number(delta) > 0 ? 'move.adjustUp' : 'move.adjustDown')
    case 'debt_gave': return t('move.debtGave', { name })
    case 'debt_received': return t('move.debtReceived', { name })
  }
}

/** Opens the record behind a line of history: a transaction, a transfer or an adjustment. */
function MovementDialog({ movement, onClose }: { movement: Movement; onClose: () => void }) {
  const { t, signed, date } = useLocale()
  const { run, pending } = useAction()
  const { source, source_id: id } = movement
  const path = source.startsWith('transfer') ? 'transfers' : source === 'adjustment' ? 'wallet-adjustments' : 'transactions'
  const { data } = useQuery({ queryKey: [`/${path}/${id}`], queryFn: async () => (await api.get<unknown>(`/${path}/${id}`)).data })
  if (!data) return null
  if (path === 'transactions') return <TransactionForm transaction={data as Transaction} onClose={onClose} />
  if (path === 'transfers') return <TransactionForm transfer={data as Transfer} onClose={onClose} />
  const { delta, wallet_name: wallet, occurred_on: day, note } = data as Adjustment
  const facts = [[t('common.wallet'), wallet], [t('common.date'), date(day)], [t('common.note'), note || t('common.none')]]
  const remove = async () => {
    if (!(await ask({ title: t('adjust.deleteAsk'), yes: t('common.delete') }))) return
    if (await run(() => api.delete(`/${path}/${id}`), { done: t('adjust.deleted') })) onClose()
  }
  return (
    <Modal
      title={t('move.adjust')}
      width={420}
      onClose={onClose}
      onSubmit={onClose}
      footer={<><Button kind="danger" size="large" disabled={pending} onClick={remove}>{t('common.delete')}</Button><Button type="submit" size="large">{t('common.close')}</Button></>}
    >
      <div className={`text-[28px] font-semibold tracking-tight ${signClass(delta)}`}>{signed(delta)}</div>
      <Card className="px-4 py-1">
        {facts.map(([label, value]) => (
          <div key={label} className="flex min-h-11 items-center justify-between gap-6"><span className="text-muted">{label}</span><span className="text-right font-medium">{value}</span></div>
        ))}
      </Card>
    </Modal>
  )
}
