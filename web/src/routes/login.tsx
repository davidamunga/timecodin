import { useState } from 'react'
import { createFileRoute, Link, redirect, useNavigate, useRouter } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { useForm } from '@tanstack/react-form'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { PasswordInput, PasswordInputControl, PasswordInputToggle } from '@ui-sdk/react/password-input'
import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import { passkeyError, passkeysWork, signWithPasskey } from '../lib/passkey'
import { api, ApiError, type DemoAccount } from '../lib/api'
import { SourceNote } from '../components/SourceNote'
import { Wordmark } from '../components/Logo'
import { CopyLine } from '../components/CopyLine'

/** Only same-site paths, so a crafted link cannot bounce people elsewhere. Browsers read \ as / and skip tabs and line breaks. */
const safeNext = (v: unknown) => (typeof v === 'string' && /^\/(?![/\\])[^\\\x00-\x1f]*$/.test(v) ? v : undefined)

export const Route = createFileRoute('/login')({
  validateSearch: (s: Record<string, unknown>): { next?: string; error?: string; challenge?: string; reset?: boolean } => ({
    reset: s.reset === true || s.reset === 'true' || s.reset === 1 ? true : undefined,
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

type Mode = 'signin' | 'signup' | 'key'

/** What went wrong on the way back from GitHub, Google or SSO. */
const OUTSIDE_ERRORS: Record<string, string> = {
  expired: 'That sign-in took too long or was started elsewhere. Try again.',
  cancelled: 'Sign-in was cancelled.',
  no_account: 'No TimeCodin account uses that sign-in yet. Sign in another way, then connect it from your account page.',
  provider_failed: 'The sign-in provider didn’t answer as expected. Try again.',
  provider_unavailable: 'The sign-in provider can’t be reached right now.',
  signup_failed: 'Couldn’t create your account. Try again.',
  signup_limited: 'Too many new accounts from your network. Try again in an hour.',
}
const USERNAME = /^[a-z0-9][a-z0-9-]{1,37}[a-z0-9]$/
const KEY = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

function Login() {
  const { signup, demo, providers, key_sign_in: keySignIn, email: canEmail, passkeys } = Route.useLoaderData()
  const { next, error: outsideError, challenge: fromProvider, reset } = Route.useSearch()
  const [challenge, setChallenge] = useState<string | null>(fromProvider ?? null)
  const navigate = useNavigate()
  const router = useRouter()
  const goIn = async () => (next ? router.history.push(next) : navigate({ to: '/' }))
  const qc = useQueryClient()
  const [mode, setMode] = useState<Mode>('signin')
  const [newKey, setNewKey] = useState<string | null>(null)

  const [serverError, setServerError] = useState<string | null>(null)
  const [passkeyBusy, setPasskeyBusy] = useState(false)
  const withPasskey = passkeys && passkeysWork()
  const passkeySignIn = async () => {
    setServerError(null)
    setPasskeyBusy(true)
    try {
      const { ceremony, options } = await api.beginPasskeyLogin()
      const credential = await signWithPasskey(options)
      await api.passkeyLogin(ceremony, credential)
      qc.clear()
      await goIn()
    } catch (err) {
      setServerError(err instanceof ApiError ? err.message : passkeyError(err))
    } finally {
      setPasskeyBusy(false)
    }
  }
  const form = useForm({
    defaultValues: { username: '', password: '', api_key: '' },
    onSubmit: async ({ value }) => {
      setServerError(null)
      try {
        if (mode === 'signup') {
          const r = await api.register({ username: value.username.trim().toLowerCase(), password: value.password })
          setNewKey(r.api_key) // shown once, before entering the app
          return
        }
        const r =
          mode === 'key'
            ? await api.login({ api_key: value.api_key.trim() })
            : await api.login({ username: value.username.trim().toLowerCase(), password: value.password })
        if (r.two_factor && r.challenge) return setChallenge(r.challenge)
        qc.clear()
        await goIn()
      } catch (err) {
        return setServerError(err instanceof ApiError ? err.message : 'Could not reach the server')
      }
    },
  })

  if (newKey) return <KeyReveal apiKey={newKey} onDone={goIn} />
  if (challenge)
    return (
      <CodeStep
        challenge={challenge}
        onDone={async () => {
          qc.clear()
          await goIn()
        }}
        onRestart={() => setChallenge(null)}
      />
    )

  const verb = mode === 'signup' ? 'Create account' : 'Sign in'

  return (
    <main className="auth">
      <section className="auth-form" aria-labelledby="auth-title">
        <span className="wordmark" aria-label="TimeCodin">
          <Wordmark />
        </span>
        <div className="auth-head">
          <h1 id="auth-title">{mode === 'signup' ? 'Create your account' : 'Sign in'}</h1>
          <p>Time tracking for the editor you already use.</p>
        </div>

        {(providers.length > 0 || withPasskey) && (
          <div className="sso">
            {withPasskey && (
              <button type="button" className="btn" onClick={passkeySignIn} disabled={passkeyBusy}>
                Sign in with a passkey
              </button>
            )}
            {providers.map((p) => (
              <a key={p.id} className="btn" href={`/api/auth/oauth/${encodeURIComponent(p.id)}`}>
                Continue with {p.name}
              </a>
            ))}
            <p className="sso-or" aria-hidden>
              <span>or</span>
            </p>
          </div>
        )}
        {outsideError && (
          <p role="alert" className="field-error" style={{ textAlign: 'center' }}>
            {OUTSIDE_ERRORS[outsideError] ?? 'Sign-in didn’t work. Try again.'}
          </p>
        )}
        {reset && (
          <p role="status" className="small" style={{ textAlign: 'center' }}>
            Your password is changed, and every device was signed out. Sign in with the new one.
          </p>
        )}

        <SegmentedControl
          aria-label="How to sign in"
          value={mode}
          onValueChange={(v) => {
            if (!v) return
            setMode(v as Mode)
            form.reset()
          }}
          className="segmented"
          style={{ width: 'auto' }}
        >
          <SegmentedControlIndicator />
          <SegmentedControlItem value="signin">Password</SegmentedControlItem>
          {signup && <SegmentedControlItem value="signup">Sign up</SegmentedControlItem>}
          {keySignIn && <SegmentedControlItem value="key">API key</SegmentedControlItem>}
        </SegmentedControl>

        <form
          noValidate
          style={{ display: 'grid', gap: '1.2rem' }}
          onSubmit={(e) => {
            e.preventDefault()
            form.handleSubmit()
          }}
        >
          {mode === 'key' ? (
            <form.Field
              name="api_key"
              validators={{ onSubmit: ({ value }) => (!KEY.test(value.trim()) ? 'Enter a valid API key (a UUID).' : undefined) }}
            >
              {(field) => (
                <Field invalid={field.state.meta.errors.length > 0 || undefined}>
                  <FieldLabel>API key</FieldLabel>
                  <Input
                    placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
                    autoComplete="off"
                    spellCheck={false}
                    value={field.state.value}
                    onChange={(e) => field.handleChange(e.currentTarget.value)}
                  />
                  {field.state.meta.errors[0] && <span className="field-error">{field.state.meta.errors[0]}</span>}
                  <span className="field-hint">
                    The key you gave <code>timecodin login</code>. Self-hosting? It was printed when the server first
                    started.
                  </span>
                </Field>
              )}
            </form.Field>
          ) : (
            <>
              <form.Field
                name="username"
                validators={{
                  onSubmit: ({ value }) =>
                    !value.trim()
                      ? 'Enter your username'
                      : mode === 'signup' && !USERNAME.test(value.trim().toLowerCase())
                        ? '3–39 letters, digits or dashes; no dash at the ends.'
                        : undefined,
                }}
              >
                {(field) => (
                  <Field invalid={field.state.meta.errors.length > 0 || undefined}>
                    <FieldLabel>Username</FieldLabel>
                    <Input
                      autoComplete="username"
                      autoCapitalize="none"
                      spellCheck={false}
                      value={field.state.value}
                      onChange={(e) => field.handleChange(e.currentTarget.value)}
                      onBlur={field.handleBlur}
                    />
                    {field.state.meta.errors[0] && <span className="field-error">{field.state.meta.errors[0]}</span>}
                    {mode === 'signup' && !field.state.meta.errors[0] && (
                      <span className="field-hint">Also the name of your personal workspace.</span>
                    )}
                  </Field>
                )}
              </form.Field>
              <form.Field
                name="password"
                validators={{
                  onSubmit: ({ value }) =>
                    !value ? 'Enter your password' : mode === 'signup' && value.length < 8 ? 'At least 8 characters.' : undefined,
                }}
              >
                {(field) => (
                  <Field invalid={field.state.meta.errors.length > 0 || undefined}>
                    <FieldLabel>Password</FieldLabel>
                    <PasswordInput value={field.state.value} onValueChange={(v: string) => field.handleChange(v)}>
                      <PasswordInputControl />
                      {/* Icon-only: the default theme draws the eye. */}
                      <PasswordInputToggle aria-label="Show password" />
                    </PasswordInput>
                    {field.state.meta.errors[0] && <span className="field-error">{field.state.meta.errors[0]}</span>}
                    {mode === 'signin' && canEmail && (
                      <Link to="/forgot" className="field-hint">
                        Forgot your password?
                      </Link>
                    )}
                  </Field>
                )}
              </form.Field>
            </>
          )}

          <form.Subscribe selector={(s) => [s.isSubmitting, serverError] as const}>
            {([busy, err]) => (
              <>
                {err && (
                  <p role="alert" className="field-error">
                    {String(err)}
                  </p>
                )}
                <button type="submit" className="btn btn-primary" disabled={busy}>
                  {busy ? 'Please wait…' : verb}
                </button>
              </>
            )}
          </form.Subscribe>
        </form>

        {demo && <DemoPanel demo={demo} />}
      </section>
      <SourceNote />
    </main>
  )
}

/** Offered when the server runs with -demo: the shared credentials, and a
 * button that signs in with them. */
function DemoPanel({ demo }: { demo: DemoAccount }) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  return (
    <aside className="demo-panel" aria-labelledby="demo-title">
      <div>
        <h2 id="demo-title">Try the demo</h2>
        <p className="muted small">A read-only account with a year of sample data and a small team.</p>
      </div>
      <dl className="demo-creds">
        <div>
          <dt>Username</dt>
          <dd>
            <code>{demo.username}</code>
          </dd>
        </div>
        <div>
          <dt>Password</dt>
          <dd>
            <code>{demo.password}</code>
          </dd>
        </div>
      </dl>
      {error && (
        <p role="alert" className="field-error">
          {error}
        </p>
      )}
      <button
        type="button"
        className="btn"
        disabled={busy}
        onClick={async () => {
          setBusy(true)
          setError(null)
          try {
            await api.login({ username: demo.username, password: demo.password })
            qc.clear()
            await navigate({ to: '/o/$org', params: { org: demo.org } })
          } catch (err) {
            setError(err instanceof ApiError ? err.message : 'Could not reach the server')
            setBusy(false)
          }
        }}
      >
        {busy ? 'Signing in…' : 'Sign in as demo'}
      </button>
    </aside>
  )
}

function KeyReveal({ apiKey, onDone }: { apiKey: string; onDone: () => void }) {
  const snippet = `timecodin login -server ${window.location.origin}`
  return (
    <main className="auth">
      <section className="auth-form" aria-labelledby="ready-title" style={{ width: 'min(100%, 28rem)' }}>
        <span className="wordmark" aria-label="TimeCodin">
          <Wordmark />
        </span>
        <div className="auth-head">
          <h1 id="ready-title">Connect your editor</h1>
        </div>
        <p>
          Run this on your computer. It opens this site so you can allow the computer; there’s no key to copy. Then
          install the TimeCodin extension in your editor.
        </p>
        <CopyLine label="Command" text={snippet} />
        <p className="muted small" style={{ margin: 0 }}>
          Using a WakaTime plugin instead? It needs your account key. <strong>It is shown only now.</strong>
        </p>
        <CopyLine label="Account API key" text={apiKey} />
        <div style={{ display: 'flex', gap: '0.7rem' }}>
          <button type="button" className="btn btn-primary" onClick={onDone}>
            Continue
          </button>
        </div>
      </section>
    </main>
  )
}

/** The second half of signing in: the code from an authenticator app, or
 * one of the recovery codes. */
function CodeStep({ challenge, onDone, onRestart }: { challenge: string; onDone: () => void; onRestart: () => void }) {
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [recovery, setRecovery] = useState(false)
  return (
    <main className="auth">
      <section className="auth-form" aria-labelledby="code-title">
        <span className="wordmark" aria-label="TimeCodin">
          <Wordmark />
        </span>
        <div className="auth-head">
          <h1 id="code-title">Enter your code</h1>
          <p>{recovery ? 'Use one of the recovery codes you saved. Each works once.' : 'Open your authenticator app and enter the 6-digit code for TimeCodin.'}</p>
        </div>
        <form
          style={{ display: 'grid', gap: '1.2rem' }}
          onSubmit={async (e) => {
            e.preventDefault()
            setError(null)
            setBusy(true)
            try {
              await api.completeTwoFactor(challenge, code)
              onDone()
            } catch (err) {
              setError(err instanceof ApiError ? err.message : 'Could not reach the server')
              setBusy(false)
            }
          }}
        >
          <Field>
            <FieldLabel>{recovery ? 'Recovery code' : 'Code'}</FieldLabel>
            <Input
              autoFocus
              value={code}
              onChange={(e) => setCode(e.currentTarget.value)}
              inputMode={recovery ? 'text' : 'numeric'}
              autoComplete="one-time-code"
              placeholder={recovery ? 'xxxx-xxxx-xx' : '123456'}
              className={recovery ? undefined : 'code-input'}
            />
          </Field>
          {error && (
            <p role="alert" className="field-error">
              {error}
            </p>
          )}
          <button type="submit" className="btn btn-primary" disabled={busy || code.trim().length < 6}>
            {busy ? 'Checking…' : 'Sign in'}
          </button>
        </form>
        <p className="small muted" style={{ textAlign: 'center' }}>
          <button
            type="button"
            className="linklike"
            onClick={() => {
              setRecovery(!recovery)
              setCode('')
              setError(null)
            }}
          >
            {recovery ? 'Use the authenticator app' : 'Use a recovery code'}
          </button>
          {' · '}
          <button type="button" className="linklike" onClick={onRestart}>
            Start over
          </button>
        </p>
      </section>
    </main>
  )
}
