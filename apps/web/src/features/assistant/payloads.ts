import type {
  Category, DebtDetail, DebtEntry, DebtList, DebtPerson, Goal, Kind, Memory, Overview, QuickEntry, RecurringList, RecurringRule, Transaction,
  TransactionList, Transfer, Wallet, WalletDetail, WalletList,
} from '../../api/types.ts'
import type { LimitState } from '../../lib/limit.ts'
import type { ReceiptPayload } from './receipt.ts'

export interface TransactionsSaved { operation: string; items: Transaction[]; count: number; total: string; set?: Record<string, string> }
export interface Named { operation: string; name: string; icon?: string; color?: string; amount?: string; kind?: string; detail?: string }
export interface Adjusted { wallet: Wallet; before: string; after: string; delta: string }
export type Transferred = Transfer & { from: Wallet; to: Wallet }
export interface GoalSaved { goal: Goal; direction: string; amount: string; previous_saved: string }
interface Figures { total: string; count: number; average: string }
export interface Stats { group_by: string; result: { from: string; to: string; kind: Kind; summary: Figures; average_per_day: string; groups?: (Figures & { key: string; share: number })[] } }
export interface Comparison {
  kind: Kind; from: string; to: string; previous_from: string; previous_to: string; current: Figures; previous: Figures; change: string
  by_category: { name: string; current: string; previous: string; change: string }[]
}
export interface MonthForecast { month: string; spent: string; daily: string[]; forecast: string; days_elapsed: number; days_left: number; previous_month: string; previous_spent: string; low_confidence: boolean }
export interface LimitStatus { category_id: string; name: string; icon: string; color: string; spent: string; limit: string; state: LimitState }
export interface BalanceForecast { until: string; balance: string; forecast: string; lowest_balance: string; lowest_on: string; low_confidence: boolean }
export interface Notable { transaction_id: string; note: string; category: string; wallet: string; amount: string; occurred_on: string; typical?: string }
export interface Anomalies { unusually_large: Notable[] | null; possible_duplicates: Notable[][] | null; category_surges: { category: string; current: string; average: string }[] | null }
export interface Repetition { name: string; kind: Kind; amount: string; frequency: 'day' | 'week' | 'month' | 'year'; count: number; last_on: string }
export interface GoalPlans { items: { id: string; name: string; target_amount: string; saved: string; missing: string; monthly_needed: string | null; average_monthly_deposit: string; projected_month: string | null; late: boolean | null }[] }
interface Situation { month: MonthForecast; balance: BalanceForecast; cash_flow: string }
export interface Assumption { type: string; name?: string; kind?: string; amount: string; on: string | null }
export type PurchaseVerdict = 'ok' | 'tight' | 'goals' | 'short' | 'need_income'
export interface PurchaseDelay { goal_id: string; name: string; amount: string; months: number | null }
export interface PurchaseDay {
  on: string
  verdict: PurchaseVerdict
  lowest_balance: string
  lowest_on: string
  reserved_for_goals: string
  free: string
  from_goals: string
  delays: PurchaseDelay[]
}
export interface PurchaseIncome { amount: string; day: number | null; source: 'rule' | 'stated' }
export interface PurchasePayload {
  name: string
  amount: string
  keep: string
  income: PurchaseIncome | null
  day: PurchaseDay
  wait: PurchaseDay | null
  low_confidence: boolean
}
export interface ProposedLimit {
  category_id: string
  name: string
  icon: string
  color: string
  usual: string
  limit: string
  cut: string
}
export interface LimitPlanPayload {
  items: ProposedLimit[]
  save: string | null
  freed: string
  enough: boolean
  months_used: number
}

/** What every kind of card carries. The keys are the card types the server sends. */
export interface Payloads {
  overview: Overview
  transactions: TransactionList & { filter: { from?: string; to?: string; kind?: string; wallet_ids?: string[] | null; category_ids?: string[] | null; uncategorized?: boolean; text?: string; min_amount?: string | null; max_amount?: string | null } }
  wallets: WalletList
  wallet: WalletDetail
  categories: { month: string; items: Category[] }
  limits: { month: string; items: LimitStatus[] }
  debts: DebtList
  debt_person: DebtDetail
  goals: { items: Goal[] }
  recurring: RecurringList
  quick_entries: { items: QuickEntry[] }
  transactions_saved: TransactionsSaved
  transaction_updated: { before: Transaction; after: Transaction }
  wallet_saved: Wallet
  adjusted: Adjusted
  transfer_saved: Transferred
  category_saved: Category
  changed: Named
  debt_saved: { entry: DebtEntry; person: DebtPerson }
  goal_saved: GoalSaved
  recurring_saved: RecurringRule
  undone: unknown
  stats: Stats
  comparison: Comparison
  month_forecast: MonthForecast
  balance_forecast: BalanceForecast
  anomalies: Anomalies
  repetitions: { items?: Repetition[] } | Repetition[]
  goal_plan: GoalPlans
  scenario: { changes: Assumption[]; result: { before: Situation; after: Situation; cash_flow_month: string } }
  calculation: { expression: string; result: string | number }
  screen: { screen: string; id: string | null; month: string | null }
  export: { format: string; from: string | null; to: string | null }
  choices: { options: { label: string; detail?: string }[] }
  confirm: { operation: string; preview: TransactionsSaved | Named | Adjusted }
  receipt: ReceiptPayload
  purchase: PurchasePayload
  limit_plan: LimitPlanPayload
  memory_saved: Memory
  memory_deleted: Memory
}
