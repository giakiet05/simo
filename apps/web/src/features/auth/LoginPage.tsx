import { GoogleLogin, GoogleOAuthProvider } from '@react-oauth/google'
import { useState } from 'react'
import { api } from '../../api/client.ts'
import { errorText } from '../../lib/action.ts'
import { useLocale } from '../../lib/locale.ts'
import { Button } from '../../ui/controls.tsx'
import { TextField } from '../../ui/fields.tsx'
import { Logo } from '../../ui/Logo.tsx'

const clientId = import.meta.env.VITE_GOOGLE_CLIENT_ID ?? ''
const devLogin = import.meta.env.VITE_DEV_LOGIN === 'true'

/** Signs in with Google. The session arrives as a cookie that scripts cannot read. */
export function LoginPage({ onSignedIn }: { onSignedIn: () => Promise<void> }) {
  const { t, language } = useLocale()
  const [problem, setProblem] = useState<string | null>(null)
  const signIn = async (token: string | undefined) => {
    if (!token) return setProblem(t('auth.failed'))
    try {
      const { data } = await api.post<{ is_new: boolean }>('/auth/google', { id_token: token, platform: 'web' })
      if (data.is_new) {
        await api.patch('/me', { language, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone })
      }
      await onSignedIn()
    } catch (error) {
      setProblem(errorText(error, { t }))
    }
  }
  return (
    <main className="flex min-h-dvh items-center justify-center bg-brand p-4">
      <div className="flex w-full max-w-110 flex-col items-center rounded-[28px] bg-white px-9 py-10 text-center">
        <Logo size={88} />
        <h1 className="mt-5 text-[28px] font-semibold tracking-tight">Simo</h1>
        <p className="mt-1 mb-8 text-muted">{t('app.tagline')}</p>
        {clientId && (
          <GoogleOAuthProvider clientId={clientId} locale={language}>
            <GoogleLogin width="320" size="large" shape="pill" text="signin_with" onSuccess={({ credential }) => signIn(credential)} onError={() => setProblem(t('auth.failed'))} />
          </GoogleOAuthProvider>
        )}
        {devLogin && <DevSignIn onToken={signIn} />}
        {problem && <p role="alert" className="mt-5 font-medium text-error">{problem}</p>}
      </div>
    </main>
  )
}

/** Signs in without Google on a development server. */
function DevSignIn({ onToken }: { onToken: (token: string) => Promise<void> }) {
  const { t } = useLocale()
  const [email, setEmail] = useState('demo@example.test')
  return (
    <form
      className="mt-4 flex w-full flex-col gap-3 text-left"
      onSubmit={(event) => {
        event.preventDefault()
        void onToken(`dev:${email}`)
      }}
    >
      <TextField label="Email" value={email} onChange={setEmail} />
      <Button type="submit" size="large">{t('auth.dev')}</Button>
    </form>
  )
}
