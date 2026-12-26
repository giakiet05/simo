import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useMemo, useState } from 'react'
import { Navigate, Route, Routes } from 'react-router'
import { connection } from './api/client.ts'
import { useProfile } from './api/queries.ts'
import type { Profile } from './api/types.ts'
import { AssistantPage } from './features/assistant/AssistantPage.tsx'
import { LoginPage } from './features/auth/LoginPage.tsx'
import { CategoriesPage } from './features/categories/CategoriesPage.tsx'
import { DebtsPage } from './features/debts/DebtsPage.tsx'
import { GoalsPage } from './features/goals/GoalsPage.tsx'
import { OverviewPage } from './features/overview/OverviewPage.tsx'
import { RecurringPage } from './features/recurring/RecurringPage.tsx'
import { SettingsPage } from './features/settings/SettingsPage.tsx'
import { Shell } from './features/shell/Shell.tsx'
import { StatsPage } from './features/stats/StatsPage.tsx'
import { TransactionsPage } from './features/transactions/TransactionsPage.tsx'
import { WalletsPage } from './features/wallets/WalletsPage.tsx'
import { createLocale, LocaleContext } from './lib/locale.ts'
import { ConfirmHost, Toaster } from './ui/hosts.tsx'
import { Button } from './ui/controls.tsx'
import { Logo } from './ui/Logo.tsx'

/** Returns a value that changes when the calendar day may have changed. */
function useMinute(): number {
  const [minute, setMinute] = useState(() => Math.floor(Date.now() / 60_000))
  useEffect(() => {
    const timer = setInterval(() => setMinute(Math.floor(Date.now() / 60_000)), 60_000)
    return () => clearInterval(timer)
  }, [])
  return minute
}

function localeOf(profile: Profile | undefined) {
  const language = profile?.language ?? (navigator.language.startsWith('en') ? 'en' : 'vi')
  const timezone = profile?.timezone ?? Intl.DateTimeFormat().resolvedOptions().timeZone
  return createLocale(language, profile?.currency ?? 'VND', timezone)
}

/** Decides between the sign-in page and the application. */
export function App() {
  const client = useQueryClient()
  const [signedOut, setSignedOut] = useState(false)
  const profile = useProfile()
  const minute = useMinute()
  // The minute is not used directly: it makes "today" move on at midnight.
  // oxlint-disable-next-line react/exhaustive-deps
  const fresh = useMemo(() => localeOf(profile.data), [profile.data, minute])
  const [locale, setLocale] = useState(fresh)
  if (locale.today !== fresh.today || locale.language !== fresh.language || locale.currency !== fresh.currency || locale.timezone !== fresh.timezone) {
    setLocale(fresh)
  }
  useEffect(() => {
    connection.onExpired = () => {
      setSignedOut(true)
      client.removeQueries({ predicate: ({ queryKey }) => queryKey[0] !== '/me' })
    }
    return () => {
      connection.onExpired = () => {}
    }
  }, [client])
  useEffect(() => {
    document.documentElement.lang = locale.language
  }, [locale.language])

  const signedIn = async () => {
    client.clear()
    setSignedOut(false)
    await profile.refetch()
  }
  return (
    <LocaleContext value={locale}>
      {signedOut ? (
        <LoginPage onSignedIn={signedIn} />
      ) : profile.data ? (
        <Pages profile={profile.data} />
      ) : (
        <main className="flex min-h-dvh flex-col items-center justify-center gap-6 bg-brand text-white">
          <Logo size={88} light />
          {profile.isError && (
            <>
              <p role="alert">{locale.t('net.loadFailed')}</p>
              <Button kind="soft" onClick={() => profile.refetch()}>{locale.t('common.retry')}</Button>
            </>
          )}
        </main>
      )}
      <ConfirmHost />
      <Toaster />
    </LocaleContext>
  )
}

function Pages({ profile }: { profile: Profile }) {
  return (
    <Routes>
      <Route element={<Shell />}>
        <Route index element={<OverviewPage profile={profile} />} />
        <Route path="assistant" element={<AssistantPage />} />
        <Route path="transactions" element={<TransactionsPage />} />
        <Route path="stats" element={<StatsPage />} />
        <Route path="wallets/:id?" element={<WalletsPage />} />
        <Route path="categories/:id?" element={<CategoriesPage />} />
        <Route path="goals/:id?" element={<GoalsPage />} />
        <Route path="recurring" element={<RecurringPage />} />
        <Route path="debts/:id?" element={<DebtsPage />} />
        <Route path="settings" element={<SettingsPage profile={profile} />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}
