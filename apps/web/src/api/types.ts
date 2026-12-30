import type { Day, Month } from '../lib/dates.ts'
import type { Schedule } from '../lib/schedule.ts'

/** Decimal text such as "45000". Only turned into a number for display. */
export type Amount = string
export type Kind = 'expense' | 'income'

export type NoticeGroup = 'limit' | 'short' | 'regular' | 'week'

export interface Profile {
  id: string
  email: string
  display_name: string
  avatar_url: string | null
  timezone: string
  language: 'vi' | 'en'
  theme: string
  currency: string
  muted_notices: NoticeGroup[]
  onboarding: { has_wallet: boolean; has_transaction: boolean }
  /** Only true on development servers. */
  can_wipe: boolean
}

export interface Look {
  icon: string
  color: string
}

export interface Wallet extends Look {
  id: string
  name: string
  initial_balance: Amount
  balance: Amount
  is_default: boolean
  exclude_from_total: boolean
}

export interface WalletList {
  items: Wallet[]
  total_assets: Amount
}

export interface WalletDetail extends Wallet {
  month: Month
  inflow: Amount
  outflow: Amount
}

export interface Movement {
  source:
    | Kind | 'refund' | 'transfer_out' | 'transfer_in' | 'adjustment'
    | 'debt_gave' | 'debt_received'
  source_id: string
  occurred_on: Day
  created_at: string
  note: string
  delta: Amount
  title: string | null
  category_icon: string | null
  category_color: string | null
}

export interface Transfer {
  id: string
  from_wallet_id: string
  from_wallet_name: string
  to_wallet_id: string
  to_wallet_name: string
  amount: Amount
  note: string
  occurred_on: Day
  created_at: string
}

export interface Adjustment {
  id: string
  wallet_id: string
  wallet_name: string
  delta: Amount
  note: string
  occurred_on: Day
}

export interface Category extends Look {
  id: string
  kind: Kind
  name: string
  total: Amount
  count: number
  limit: Amount | null
  left: Amount | null
}

export interface CategoryTotal {
  category_id: string | null
  name: string | null
  icon: string | null
  color: string | null
  total: Amount
  count: number
  share: number
  limit: Amount | null
  left: Amount | null
}

export interface Transaction {
  id: string
  /** A transfer moves money from wallet_id to to_wallet_id and has no category. */
  kind: Kind | 'refund' | 'transfer'
  amount: Amount
  formula: string | null
  note: string
  wallet_id: string
  wallet_name: string
  wallet_icon: string
  wallet_color: string
  to_wallet_id: string | null
  to_wallet_name: string | null
  to_wallet_icon: string | null
  to_wallet_color: string | null
  category_id: string | null
  category_name: string | null
  category_icon: string | null
  category_color: string | null
  occurred_on: Day
  effective_month: Month | null
  created_at: string
}

export interface TransactionList {
  items: Transaction[]
  /** Totals of every month and year on the page, over the whole filtered result. */
  months: { month: Month; income: Amount; expense: Amount }[]
  years: { year: number; income: Amount; expense: Amount }[]
  summary: { count: number; income: Amount; expense: Amount }
}

export interface QuickEntry {
  id: string
  name: string
  amount: Amount
  category_id: string | null
  category_icon: string | null
  category_color: string | null
  wallet_id: string | null
  wallet_name: string | null
  pin_position: number | null
}

export interface MonthFlow {
  month: Month
  income: Amount
  expense: Amount
  net: Amount
}

export interface Overview {
  month: Month
  income: Amount
  expense: Amount
  categories: CategoryTotal[]
  expense_by_month: MonthFlow[]
  recent_transactions: Transaction[]
  wallets: Wallet[]
  total_assets: Amount
  quick_entries: QuickEntry[]
}

export interface Goal extends Look {
  id: string
  name: string
  target_amount: Amount
  target_date: Day | null
  note: string
  saved: Amount
  completed_on: Day | null
  missing: Amount
  monthly_needed: Amount | null
}

export interface GoalEntry {
  id: string
  direction: 'deposit' | 'withdraw'
  amount: Amount
  note: string
  occurred_on: Day
}

export interface GoalDetail extends Goal {
  entries: GoalEntry[]
}

export interface RecurringRule extends Schedule {
  id: string
  kind: Kind
  name: string
  amount: Amount
  category_id: string | null
  category_name: string | null
  category_icon: string | null
  category_color: string | null
  wallet_id: string | null
  wallet_name: string | null
  next_run_on: Day
  run_time: string
  is_active: boolean
}

export interface RecurringList {
  items: RecurringRule[]
  days: number
  upcoming_expense: Amount
  upcoming_income: Amount
}

/** A repeated payment detected from manual expenses that has no rule yet. */
export interface RegularPayment {
  key: string
  name: string
  kind: Kind
  amount: Amount
  previous_amount?: Amount
  frequency: 'week' | 'month'
  count: number
  last_on: Day
  next_on: Day
  yearly: Amount
  category_id: string | null
  category_icon: string | null
  category_color: string | null
  wallet_id: string
}

/** An active recurring expense rule paired with its annual cost. */
export interface TrackedRule {
  rule: RecurringRule
  yearly: Amount
}

/** Regular payments summary: total per year, newly found expenses and active rules. */
export interface RegularPayments {
  yearly: Amount
  found: RegularPayment[]
  tracked: TrackedRule[]
}

export type DebtDirection = 'gave' | 'received'

export interface DebtPerson {
  id: string
  name: string
  balance: Amount
  last_entry_on: Day | null
}

export interface DebtEntry {
  id: string
  person_id: string
  direction: DebtDirection
  amount: Amount
  wallet_id: string | null
  wallet_name: string | null
  note: string
  occurred_on: Day
}

export interface DebtList {
  owed_to_me: Amount
  owed_by_me: Amount
  items: DebtPerson[]
}

export interface DebtDetail extends DebtPerson {
  entries: DebtEntry[]
}

export interface ChatCard {
  type: string
  payload: unknown
  action_id?: string
  undo_id?: string
  status?: 'pending' | 'done' | 'cancelled' | 'failed' | 'undone'
}

export interface ChatAllowance {
  /** Percent of today's allowance, 0 only when nothing is left. */
  left_percent: number
  resets_at: string
}

/** One page of the conversation. The last two are only on the first page and not in searches. */
export interface ChatPage {
  items: ChatMessage[]
  remembered_from?: string | null
  allowance?: ChatAllowance
}

export interface ChatMessage {
  id: string
  role: 'user' | 'assistant'
  reply_to: string | null
  content: string
  has_image?: boolean
  cards: ChatCard[]
  status: 'running' | 'done' | 'cancelled' | 'failed'
  created_at: string
}

/** One lasting fact or preference the user asked the assistant to keep. */
export interface Memory {
  id: string
  content: string
  created_at: string
  updated_at: string
}

/** Response of GET /ai/memories. */
export interface MemoryList {
  items: Memory[]
  limit: number
}

export interface Notice {
  id: string
  kind: string
  data: Record<string, unknown>
  created_at: string
  read: boolean
}

export interface NoticeList {
  items: Notice[]
  unread: number
}
