import { useQueryClient } from '@tanstack/react-query'
import { createFileRoute, redirect, useNavigate, useRouter } from '@tanstack/react-router'
import { useState } from 'react'
import { SourceNote } from '../components/source-note'
import { AuthPage } from '../components/ui/auth-page'
import { FormError } from '../components/ui/feedback'
import { type Segment, Segmented } from '../components/ui/segmented'
import { CodeStep } from '../features/auth/code-step'
import { CredentialsForm, type Mode } from '../features/auth/credentials-form'
import { DemoPanel } from '../features/auth/demo-panel'
import { KeyReveal } from '../features/auth/key-reveal'
import { OutsideSignIn } from '../features/auth/outside-sign-in'
import { useTitle } from '../hooks/use-title'
import { api } from '../lib/api'
import { passkeysWork } from '../lib/passkey'

/** Only same-site paths, so a crafted link cannot bounce people elsewhere. Browsers read \ as / and skip tabs and line breaks. */
// biome-ignore lint/suspicious/noControlCharactersInRegex: refusing control characters is the point
const safeNext = (v: unknown) => (typeof v === 'string' && /^\/(?![/\\])[^\\\x00-\x1f]*$/.test(v) ? v : undefined)

export const Route = createFileRoute('/login')({
  validateSearch: (
    s: Record<string, unknown>,
  ): { next?: string; error?: string; challenge?: string; reset?: boolean; signup?: boolean } => ({
    reset: s.reset === true || s.reset === 'true' || s.reset === 1 ? true : undefined,
    signup: s.signup === true || undefined,
    next: safeNext(s.next),
    error: typeof s.error === 'string' ? s.error : undefined,
    challenge: typeof s.challenge === 'string' ? s.challenge : undefined,
  }),
  // Already signed in? Go straight in.
  beforeLoad: async ({ search }) => {
    try {
      await api.me()
    } catch {
      return
    }
    throw redirect({ href: search.next ?? '/' })
  },
  loader: () => api.config(),
  component: Login,
})

/** What went wrong on the way back from GitHub, Google or SSO. */
const OUTSIDE_ERRORS: Record<string, string> = {
  expired: 'That sign-in took too long or was started elsewhere. Try again.',
  cancelled: 'Sign-in was cancelled.',
  no_account:
    'No TimeCodin account uses that sign-in yet. Sign in another way, then connect it from your account page.',
  provider_failed: 'The sign-in provider didn’t answer as expected. Try again.',
  provider_unavailable: 'The sign-in provider can’t be reached right now.',
  suspended: 'This account is suspended. Ask the person who runs this server about it.',
  signup_failed: 'Couldn’t create your account. Try again.',
  signup_limited: 'Too many new accounts from your network. Try again in an hour.',
}

function Login() {
  const config = Route.useLoaderData()
  const { next, error, challenge: fromProvider, reset, signup } = Route.useSearch()
  const navigate = useNavigate()
  useTitle('TimeCodin: see where your coding time goes')
  const router = useRouter()
  const qc = useQueryClient()
  const [mode, setMode] = useState<Mode>(signup && config.signup ? 'signup' : 'signin')
  const [challenge, setChallenge] = useState<string | null>(fromProvider ?? null)
  const [newKey, setNewKey] = useState<string | null>(null)
  const goIn = () => {
    qc.clear() // nothing cached for whoever was here before
    return next ? router.history.push(next) : navigate({ to: '/' })
  }

  if (newKey) return <KeyReveal apiKey={newKey} onDone={goIn} />
  if (challenge) return <CodeStep challenge={challenge} onIn={goIn} onRestart={() => setChallenge(null)} />

  const modes: Segment<Mode>[] = [
    { value: 'signin', label: 'Password' },
    ...(config.signup ? [{ value: 'signup' as const, label: 'Sign up' }] : []),
    ...(config.key_sign_in ? [{ value: 'key' as const, label: 'API key' }] : []),
  ]
  return (
    <AuthPage
      title={mode === 'signup' ? 'Create your account' : 'Sign in'}
      intro={<p>Time tracking for the editor you already use.</p>}
      after={<SourceNote />}
    >
      <OutsideSignIn providers={config.providers} passkeys={config.passkeys && passkeysWork()} onIn={goIn} />
      <FormError center>{error && (OUTSIDE_ERRORS[error] ?? 'Sign-in didn’t work. Try again.')}</FormError>
      {reset && (
        <p role="status" className="small text-center">
          Your password is changed, and every device was signed out. Sign in with the new one.
        </p>
      )}
      <Segmented label="How to sign in" value={mode} onChange={setMode} options={modes} />
      <CredentialsForm
        key={mode}
        mode={mode}
        canReset={config.email}
        onOutcome={(o) => (o === 'in' ? goIn() : 'newKey' in o ? setNewKey(o.newKey) : setChallenge(o.challenge))}
      />
      {config.demo && <DemoPanel demo={config.demo} />}
    </AuthPage>
  )
}
