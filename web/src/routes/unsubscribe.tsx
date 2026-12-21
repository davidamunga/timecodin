import { useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { api, ApiError } from '../lib/api'
import { useLinkToken } from '../lib/linkToken'
import { Wordmark } from '../components/Logo'

export const Route = createFileRoute('/unsubscribe')({ component: Unsubscribe })

// Opening the link changes nothing: mail scanners open every link in an
// email. The button does it.
function Unsubscribe() {
  const key = useLinkToken()
  const [state, setState] = useState<'ask' | 'busy' | 'done'>('ask')
  const [error, setError] = useState<string | null>(null)
  const shownError = key === null ? 'This link is missing its code. Open it straight from the email.' : error

  return (
    <main className="auth">
      <section className="auth-form" aria-labelledby="unsub-title">
        <span className="wordmark" aria-label="TimeCodin">
          <Wordmark />
        </span>
        <div className="auth-head">
          {state === 'done' ? (
            <>
              <h1 id="unsub-title">Weekly reports are off</h1>
              <p role="status">No more reports will come to this address. You can turn them back on from your account page.</p>
            </>
          ) : (
            <>
              <h1 id="unsub-title">Stop the weekly reports?</h1>
              <p>Your account and coding time stay as they are. Password resets and security notices still come.</p>
              {shownError && <p role="alert">{shownError}</p>}
            </>
          )}
        </div>
        {state === 'done' ? (
          <Link to="/" className="btn btn-primary">
            Go to TimeCodin
          </Link>
        ) : (
          <button
            type="button"
            className="btn btn-primary"
            disabled={!key || state === 'busy'}
            onClick={async () => {
              if (!key) return
              setState('busy')
              setError(null)
              try {
                await api.unsubscribe(key)
                setState('done')
              } catch (err) {
                setError(err instanceof ApiError ? err.message : 'Could not reach the server')
                setState('ask')
              }
            }}
          >
            {state === 'busy' ? 'Turning them off…' : 'Stop weekly reports'}
          </button>
        )}
      </section>
    </main>
  )
}
