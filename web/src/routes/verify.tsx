import { useEffect, useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '../lib/api'
import { useLinkToken } from '../lib/linkToken'
import { Wordmark } from '../components/Logo'

export const Route = createFileRoute('/verify')({ component: Verify })

function Verify() {
  const token = useLinkToken()
  const qc = useQueryClient()
  const [done, setDone] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (token === null) setError('This link is missing its code. Open it straight from the email.')
    if (!token) return
    api.verifyEmail(token).then(
      (r) => {
        setDone(r.email)
        qc.invalidateQueries({ queryKey: ['account'] })
      },
      (err) => setError(err instanceof ApiError ? err.message : 'Could not reach the server'),
    )
  }, [token, qc])

  return (
    <main className="auth">
      <section className="auth-form" aria-labelledby="verify-title">
        <span className="wordmark" aria-label="TimeCodin">
          <Wordmark />
        </span>
        <div className="auth-head">
          {done ? (
            <>
              <h1 id="verify-title">Email confirmed</h1>
              <p role="status">
                <b>{done}</b> is now your account’s email. If you forget your password, a reset link can go there.
              </p>
            </>
          ) : error ? (
            <>
              <h1 id="verify-title">Couldn’t confirm it</h1>
              <p role="alert">{error}</p>
            </>
          ) : (
            <p className="muted">Confirming…</p>
          )}
        </div>
        <Link to="/" className="btn btn-primary">
          Go to TimeCodin
        </Link>
      </section>
    </main>
  )
}
