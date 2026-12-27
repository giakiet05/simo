import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query'
import type { Month } from '../lib/dates.ts'
import { ApiError, api, query } from './client.ts'
import type {
  Category, CategoryTotal, DebtDetail, DebtList, Goal, GoalDetail, Kind, MemoryList, MonthFlow, Movement, NoticeList, Overview, Profile,
  QuickEntry, RecurringList, RegularPayments, TransactionList, WalletDetail, WalletList,
} from './types.ts'

/** Loads one resource. The path is the cache key, so equal screens share data. */
function useResource<T>(path: string | null) {
  return useQuery({
    queryKey: [path],
    queryFn: async ({ signal }) => (await api.get<T>(path ?? '', signal)).data,
    enabled: path !== null,
    placeholderData: keepPreviousData,
  })
}

/** Loads a list page by page. */
function usePages<T>(path: string | null, params: Record<string, string | string[] | undefined>) {
  return useInfiniteQuery({
    queryKey: [path, params],
    queryFn: ({ pageParam, signal }) => api.get<T>(`${path}${query({ ...params, cursor: pageParam })}`, signal),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor,
    enabled: path !== null,
    placeholderData: keepPreviousData,
  })
}

export const profileKey = ['/me']
export const useProfile = () => useResource<Profile>('/me')
export const useOverview = (month: Month) => useResource<Overview>(`/overview?month=${month}`)
export const useCashFlow = () => useResource<{ months: MonthFlow[] }>('/stats/cash-flow')
export const useCategoryStats = (month: Month, kind: Kind) =>
  useResource<{ total: string; items: CategoryTotal[] }>(`/stats/categories?month=${month}&kind=${kind}`)
export const useWallets = () => useResource<WalletList>('/wallets')
export const useWallet = (id: string | null, month: Month) => useResource<WalletDetail>(id && `/wallets/${id}?month=${month}`)
export const useMovements = (id: string | null) => usePages<{ items: Movement[] }>(id && `/wallets/${id}/movements`, {})
export const useCategories = (month: Month) => useResource<{ items: Category[] }>(`/categories?month=${month}`)
export const useGoals = () => useResource<{ items: Goal[] }>('/goals')
export const useGoal = (id: string | null) => useResource<GoalDetail>(id && `/goals/${id}`)
export const useRecurring = () => useResource<RecurringList>('/recurring-rules')
export const useRegularPayments = () => useResource<RegularPayments>('/regular-payments')
export const useNotices = () => useResource<NoticeList>('/notices')
export const useDebts = () => useResource<DebtList>('/debt-people')
export const useDebtPerson = (id: string | null) => useResource<DebtDetail>(id && `/debt-people/${id}`)
export const useQuickEntries = () => useResource<{ items: QuickEntry[] }>('/quick-entries')

/** Loads the assistant's lasting memories; skips retries when AI is turned off. */
export const useMemories = () =>
  useQuery({
    queryKey: ['/ai/memories'],
    queryFn: async ({ signal }) => (await api.get<MemoryList>('/ai/memories', signal)).data,
    retry: (count, error) => !(error instanceof ApiError && error.code === 'AI_UNAVAILABLE') && count < 2,
    placeholderData: keepPreviousData,
  })

/** Filters of the transaction list, named like the API parameters. */
export interface TransactionFilter extends Record<string, string | string[] | undefined> {
  month?: string
  from?: string
  to?: string
  kind?: string
  wallet_id?: string
  category_id?: string
  min_amount?: string
  max_amount?: string
  q?: string
}

export const useTransactions = (filter: TransactionFilter, enabled = true) =>
  usePages<TransactionList>(enabled ? '/transactions' : null, filter)
