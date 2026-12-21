import { useEffect, useState } from 'react'
import { createFileRoute, Link, redirect } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { api, ApiError, type DeviceLogin } from '../lib/api'
import { queryClient } from '../lib/query'
import { meQuery } from '../lib/session'
import { Wordmark } from '../components/Logo'

export const Route = createFileRoute('/device')({
  validateSearch: (s: Record<string, unknown>): { code?: string } => ({ code: typeof s.code === 'string' ? s.code : undefined }),
  // Approving needs a browser sign-in; come back here after it.
  beforeLoad: async ({ location }) => {
    try {
      await queryClient.ensureQueryData(meQuery)
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) throw redirect({ to: '/login', search: { next: location.href } })
      throw err
    }
  },
  component: Device,
})

const minutesAgo = (t: number) => {
  const m = Math.round((Date.now() / 1000 - t) / 60)
  return m < 1 ? 'just now' : m === 1 ? 'a minute ago' : `${m} minutes ago`
}

function Device() {
  const { code: fromLink } = Route.useSearch()
  const [code, setCode] = useState(fromLink ?? '')
  const [found, setFound] = useState<DeviceLogin | null>(null)
  const [done, setDone] = useState<'allowed' | 'denied' | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const { data: me } = useQuery(meQuery)

  const look = async (c: string) => {
    setBusy(true)
    setError(null)
    try {
      setFound(await api.device(c))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Could not reach the server')
    } finally {
      setBusy(false)
    }
  }
  useEffect(() => {
    if (fromLink) look(fromLink)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const decide = async (allow: boolean) => {
    setBusy(true)
    setError(null)
    try {
      await api.decideDevice(found!.user_code, allow)
      setDone(allow ? 'allowed' : 'denied')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Could not reach the server')
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="auth">
      <section className="auth-form" aria-labelledby="device-title" style={{ width: 'min(100%, 26rem)' }}>
        <span className="wordmark" aria-label="TimeCodin">
          <Wordmark />
        </span>
        {done ? (
          <div className="auth-head">
            <h1 id="device-title">{done === 'allowed' ? `${found!.name} is connected` : 'Sign-in denied'}</h1>
            <p role="status">
              {done === 'allowed'
                ? 'Go back to your terminal or editor; it finishes on its own. You can revoke this computer on your account page.'
                : 'That computer gets nothing. If you didn’t start it, someone may have sent you the link: you can ignore it.'}
            </p>
          </div>
        ) : found ? (
          <>
            <div className="auth-head">
              <h1 id="device-title">Allow {found.name}?</h1>
              <p>
                It will send coding time as <b>{me?.username}</b>, and can read your time in the editor. It can’t see the
                dashboard or change settings.
              </p>
            </div>
            <dl className="demo-creds">
              <dt>Code</dt>
              <dd>
                <code>{found.user_code}</code>
              </dd>
              <dt>Started</dt>
              <dd>
                {minutesAgo(found.created_at)} from {found.ip || 'an unknown address'}
              </dd>
            </dl>
            <p className="small">
              <b>Only allow it if you just ran <code>timecodin login</code> yourself</b> and it shows this same code. If
              someone sent you this link, deny it.
            </p>
            <div style={{ display: 'grid', gap: '0.6rem' }}>
              <button type="button" className="btn btn-primary" disabled={busy} onClick={() => decide(true)}>
                {busy ? 'Please wait…' : 'Allow'}
              </button>
              <button type="button" className="btn" disabled={busy} onClick={() => decide(false)}>
                Deny
              </button>
            </div>
          </>
        ) : (
          <>
            <div className="auth-head">
              <h1 id="device-title">Connect a computer</h1>
              <p>Enter the code that <code>timecodin login</code> shows.</p>
            </div>
            <form
              style={{ display: 'grid', gap: '1.2rem' }}
              onSubmit={(e) => {
                e.preventDefault()
                look(code)
              }}
            >
              <Field invalid={error ? true : undefined}>
                <FieldLabel>Code</FieldLabel>
                <Input value={code} onChange={(e) => setCode(e.target.value)} placeholder="BCDF-GHJK" autoComplete="off" autoCapitalize="characters" spellCheck={false} />
              </Field>
              <button type="submit" className="btn btn-primary" disabled={busy || code.replace(/[^a-z]/gi, '').length !== 8}>
                {busy ? 'Checking…' : 'Continue'}
              </button>
            </form>
          </>
        )}
        {error && (
          <p role="alert" className="field-error">
            {error}
          </p>
        )}
        <p className="auth-foot muted small">
          <Link to="/">Go to TimeCodin</Link>
        </p>
      </section>
    </main>
  )
}
