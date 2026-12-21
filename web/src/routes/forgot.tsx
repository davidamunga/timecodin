import { useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { api, ApiError } from '../lib/api'
import { Wordmark } from '../components/Logo'

export const Route = createFileRoute('/forgot')({
  loader: () => api.config(),
  component: Forgot,
})

function Forgot() {
  const { email: canEmail } = Route.useLoaderData()
  const [login, setLogin] = useState('')
  const [busy, setBusy] = useState(false)
  const [sent, setSent] = useState(false)
  const [error, setError] = useState<string | null>(null)

  return (
    <main className="auth">
      <section className="auth-form" aria-labelledby="forgot-title">
        <span className="wordmark" aria-label="TimeCodin">
          <Wordmark />
        </span>
        <div className="auth-head">
          <h1 id="forgot-title">Reset your password</h1>
          {!canEmail ? (
            <p>This server can’t send email, so it can’t send a reset link. Ask whoever runs it to reset your password from the admin page.</p>
          ) : sent ? (
            <p role="status">
              If that account has a confirmed email, a link is on its way. It works once, for 30 minutes. Nothing arrived? Check spam, or the
              email on your account page.
            </p>
          ) : (
            <p>Enter your username or the email you confirmed. We’ll send a link to choose a new password.</p>
          )}
        </div>
        {canEmail && !sent && (
          <form
            style={{ display: 'grid', gap: '1.2rem' }}
            onSubmit={async (e) => {
              e.preventDefault()
              if (!login.trim()) return setError('Enter your username or email.')
              setBusy(true)
              setError(null)
              try {
                await api.forgotPassword(login.trim())
                setSent(true)
              } catch (err) {
                setError(err instanceof ApiError ? err.message : 'Could not reach the server')
              } finally {
                setBusy(false)
              }
            }}
          >
            <Field invalid={error ? true : undefined}>
              <FieldLabel>Username or email</FieldLabel>
              <Input value={login} onChange={(e) => setLogin(e.target.value)} autoComplete="username" autoFocus />
            </Field>
            {error && (
              <p role="alert" className="field-error">
                {error}
              </p>
            )}
            <button type="submit" className="btn btn-primary" disabled={busy}>
              {busy ? 'Sending…' : 'Send the link'}
            </button>
          </form>
        )}
        <p className="auth-foot muted small">
          <Link to="/login">Back to sign in</Link>
        </p>
      </section>
    </main>
  )
}
