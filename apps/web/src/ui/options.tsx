import type { Category, Kind, Wallet } from '../api/types.ts'
import { useCategories, useWallets } from '../api/queries.ts'
import { monthOf } from '../lib/dates.ts'
import { useLocale } from '../lib/locale.ts'
import { SelectField } from './fields.tsx'

/** Wallets and categories of the current month, for pickers. */
export function useChoices() {
  const { today } = useLocale()
  const wallets = useWallets().data?.items ?? []
  const categories = useCategories(monthOf(today)).data?.items ?? []
  return { wallets, categories, defaultWallet: wallets.find((wallet) => wallet.is_default) ?? wallets[0] }
}

interface PickerProps {
  value: string
  onChange: (id: string) => void
  label?: string
}

/** Picks a wallet. empty is the text of the choice without a wallet. */
export function WalletField({ value, onChange, label, empty, wallets }: PickerProps & { empty?: string; wallets: Wallet[] }) {
  const { t } = useLocale()
  return (
    <SelectField label={label ?? t('common.wallet')} value={value} onChange={onChange}>
      {empty !== undefined && <option value="">{empty}</option>}
      {wallets.map((wallet) => <option key={wallet.id} value={wallet.id}>{wallet.name}</option>)}
    </SelectField>
  )
}

/** Picks a category of one kind. */
export function CategoryField({ value, onChange, label, kind, categories }: PickerProps & { kind: Kind; categories: Category[] }) {
  const { t } = useLocale()
  return (
    <SelectField label={label ?? t('common.category')} value={value} onChange={onChange}>
      <option value="">{t('common.uncategorized')}</option>
      {categories.filter((category) => category.kind === kind).map((category) => <option key={category.id} value={category.id}>{category.name}</option>)}
    </SelectField>
  )
}

/** Chooses between expense and income. */
export function useKindOptions() {
  const { t } = useLocale()
  return [{ value: 'expense', label: t('common.expense') }, { value: 'income', label: t('common.income') }] as const
}
