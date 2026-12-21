import { useEffect, useState } from 'react'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { PasswordInput, PasswordInputControl, PasswordInputToggle } from '@ui-sdk/react/password-input'
import { api, ApiError } from '../lib/api'
import { useLinkToken } from '../lib/linkToken'
import { Wordmark } from '../components/Logo'

export const Route = createFileRoute('/reset')({ component: Reset })

function Reset() {
  const token = useLinkToken()
  const navigate = useNavigate()
  const [who, setWho] = useState<string | null>(null)
  const [dead, setDead] = useState(false)
  const [password, setPassword] = useState('')
  const [again, setAgain] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (token === null) setDead(true)
    if (!token) return
    api.peekReset(token).then(
      (r) => setWho(r.username),
      () => setDead(true),
    )
  }, [token])

  return (
    <main className="auth">
      <section className="auth-form" aria-labelledby="reset-title">
        <span className="wordmark" aria-label="TimeCodin">
          <Wordmark />
        </span>
        {dead ? (
          <div className="auth-head">
            <h1 id="reset-title">This link doesn’t work</h1>
            <p>It has expired or was already used. Reset links work once, for 30 minutes.</p>
            <Link to="/forgot" className="btn btn-primary">
              Send a new link
            </Link>
          </div>
        ) : !who ? (
          <p className="muted">Checking the link…</p>
        ) : (
          <>
            <div className="auth-head">
              <h1 id="reset-title">New password for {who}</h1>
              <p>Every device signed in to this account will be signed out. Two-step sign-in, if it’s on, stays on.</p>
            </div>
            <form
              style={{ display: 'grid', gap: '1.2rem' }}
              onSubmit={async (e) => {
                e.preventDefault()
                if (password.length < 8) return setError('At least 8 characters.')
                if (password !== again) return setError('The two passwords don’t match.')
                setBusy(true)
                setError(null)
                try {
                  await api.resetPassword(token!, password)
                  navigate({ to: '/login', search: { reset: true } })
                } catch (err) {
                  setError(err instanceof ApiError ? err.message : 'Could not reach the server')
                  setBusy(false)
                }
              }}
            >
              {/* Lets password managers save the new password for the right account. */}
              <input type="text" name="username" autoComplete="username" value={who} readOnly hidden />
              <Field>
                <FieldLabel>New password</FieldLabel>
                <PasswordInput value={password} onValueChange={(v: string) => setPassword(v)} autoComplete="new-password">
                  <PasswordInputControl autoFocus />
                  <PasswordInputToggle aria-label="Show password" />
                </PasswordInput>
              </Field>
              <Field>
                <FieldLabel>Type it again</FieldLabel>
                <PasswordInput value={again} onValueChange={(v: string) => setAgain(v)} autoComplete="new-password">
                  <PasswordInputControl />
                  <PasswordInputToggle aria-label="Show password" />
                </PasswordInput>
              </Field>
              {error && (
                <p role="alert" className="field-error">
                  {error}
                </p>
              )}
              <button type="submit" className="btn btn-primary" disabled={busy}>
                {busy ? 'Saving…' : 'Set the password'}
              </button>
            </form>
          </>
        )}
      </section>
    </main>
  )
}
