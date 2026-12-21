import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Input } from '@ui-sdk/react/input'
import { api, ApiError, confirmFirst } from '../lib/api'

const message = (err: unknown) => (err instanceof ApiError ? err.message : 'Something went wrong')
const since = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric', year: 'numeric' })

/** GitHub, Google or SSO sign-ins connected to this account. Shown only
 * when the server offers at least one. */
export function SignInMethods() {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['identities'], queryFn: api.identities })
  const [error, setError] = useState<string | null>(null)
  const params = new URLSearchParams(window.location.search)
  const linked = params.get('linked')
  const failed = params.get('link_error')
  if (!q.data || q.data.providers.length === 0) return null
  const name = (id: string | null) => q.data.providers.find((p) => p.id === id)?.name ?? id

  return (
    <div className="setting">
      <div>
        <h3>Sign-in methods</h3>
        <p>Connect an outside account to sign in without a password. Your API key and password keep working.</p>
        {linked && <p className="small" role="status">{name(linked)} is connected.</p>}
        {failed && (
          <p className="field-error" role="alert">
            {failed === 'confirm'
              ? 'Confirm it’s you first, then connect again.'
              : `That ${name(failed)} account is already connected to someone, or you already have one.`}
          </p>
        )}
      </div>
      <ul className="setting-control goal-list rule-list">
        {q.data.providers.map((p) => {
          const id = q.data.data.find((i) => i.provider === p.id)
          return (
            <li key={p.id}>
              <span>
                {p.name}
                <br />
                <span className="muted small">{id ? `${id.login || id.email || 'Connected'} · since ${since.format(id.created_at * 1000)}` : 'Not connected'}</span>
              </span>
              {id ? (
                <button
                  type="button"
                  className="linklike small"
                  onClick={async () => {
                    setError(null)
                    try {
                      await api.unlinkIdentity(p.id)
                      await qc.invalidateQueries({ queryKey: ['identities'] })
                    } catch (err) {
                      setError(message(err))
                    }
                  }}
                >
                  Disconnect
                </button>
              ) : (
                <button
                  type="button"
                  className="linklike small"
                  onClick={async () => {
                    // A new way to sign in is a way back into the account:
                    // the server wants a recent confirmation first.
                    const s = await api.confirmStatus().catch(() => null)
                    if (s && !s.fresh && !(await confirmFirst())) return
                    window.location.href = `/api/auth/oauth/${encodeURIComponent(p.id)}?link=1`
                  }}
                >
                  Connect
                </button>
              )}
            </li>
          )
        })}
        {error && <li className="field-error">{error}</li>}
      </ul>
    </div>
  )
}

type Stage = { at: 'idle' } | { at: 'password' } | { at: 'scan'; secret: string; url: string; qr: string } | { at: 'codes'; codes: string[] }

/** Two-factor sign-in with an authenticator app. */
export function TwoFactorSetting({ hasPassword }: { hasPassword: boolean }) {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['2fa'], queryFn: api.twoFactor })
  const [stage, setStage] = useState<Stage>({ at: 'idle' })
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [action, setAction] = useState<'off' | 'codes' | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const run = async (fn: () => Promise<void>) => {
    setError(null)
    setBusy(true)
    try {
      await fn()
    } catch (err) {
      setError(message(err))
    } finally {
      setBusy(false)
    }
  }
  const begin = () =>
    run(async () => {
      const s = await api.setupTwoFactor(password)
      setPassword('')
      setCode('')
      setStage({ at: 'scan', secret: s.secret, url: s.url, qr: s.qr_svg })
    })

  if (!q.data) return null
  const on = q.data.enabled

  return (
    <div className="setting">
      <div>
        <h3>Two-factor sign-in</h3>
        <p>
          {on
            ? `On. Signing in asks for a code from your authenticator app. ${q.data.recovery_left} recovery code${q.data.recovery_left === 1 ? '' : 's'} left.`
            : 'Ask for a code from an authenticator app (1Password, Google Authenticator, Authy) after your password or outside sign-in. Editor plugins keep using your API key.'}
        </p>
      </div>
      <div className="setting-control">
        {stage.at === 'codes' ? (
          <RecoveryCodes
            codes={stage.codes}
            onDone={() => {
              setStage({ at: 'idle' })
              qc.invalidateQueries({ queryKey: ['2fa'] })
            }}
          />
        ) : stage.at === 'scan' ? (
          <form
            className="twofa-setup"
            onSubmit={(e) => {
              e.preventDefault()
              run(async () => {
                const r = await api.enableTwoFactor(code)
                setStage({ at: 'codes', codes: r.recovery_codes })
              })
            }}
          >
            <p className="small" style={{ margin: 0 }}>
              Scan this with your authenticator app, then enter the code it shows.
            </p>
            {/* Server-made SVG: a white square and one path, no script. */}
            <a href={stage.url} className="twofa-qr" aria-label="Open in an authenticator app" dangerouslySetInnerHTML={{ __html: stage.qr }} />
            <p className="small muted" style={{ margin: 0 }}>
              Can’t scan? Enter this key: <code className="twofa-key">{stage.secret.match(/.{1,4}/g)?.join(' ')}</code>
            </p>
            <div className="inline-form">
              <Input autoFocus value={code} onChange={(e) => setCode(e.currentTarget.value)} inputMode="numeric" autoComplete="one-time-code" placeholder="123456" aria-label="Code from the app" className="code-input" style={{ width: '9rem' }} />
              <button type="submit" className="btn btn-sm" disabled={busy || code.trim().length < 6}>
                Turn on
              </button>
              <button type="button" className="linklike small muted" onClick={() => setStage({ at: 'idle' })}>
                Cancel
              </button>
            </div>
          </form>
        ) : stage.at === 'password' ? (
          <form
            className="inline-form"
            onSubmit={(e) => {
              e.preventDefault()
              begin()
            }}
          >
            <Input type="password" autoFocus value={password} onChange={(e) => setPassword(e.currentTarget.value)} autoComplete="current-password" placeholder="Current password" aria-label="Current password" />
            <button type="submit" className="btn btn-sm" disabled={busy || !password}>
              Continue
            </button>
          </form>
        ) : on ? (
          action ? (
            <form
              className="inline-form"
              onSubmit={(e) => {
                e.preventDefault()
                run(async () => {
                  if (action === 'off') {
                    await api.disableTwoFactor(code)
                    await qc.invalidateQueries({ queryKey: ['2fa'] })
                  } else {
                    const r = await api.newRecoveryCodes(code)
                    setStage({ at: 'codes', codes: r.recovery_codes })
                  }
                  setAction(null)
                  setCode('')
                })
              }}
            >
              <Input autoFocus value={code} onChange={(e) => setCode(e.currentTarget.value)} autoComplete="one-time-code" placeholder="Code or recovery code" aria-label="Code" style={{ width: '12rem' }} />
              <button type="submit" className={action === 'off' ? 'btn btn-sm btn-danger' : 'btn btn-sm'} disabled={busy || code.trim().length < 6}>
                {action === 'off' ? 'Turn off' : 'Make new codes'}
              </button>
              <button type="button" className="linklike small muted" onClick={() => setAction(null)}>
                Cancel
              </button>
            </form>
          ) : (
            <div className="inline-form">
              <button type="button" className="btn btn-sm" onClick={() => setAction('codes')}>
                New recovery codes
              </button>
              <button type="button" className="linklike small" onClick={() => setAction('off')}>
                Turn off
              </button>
            </div>
          )
        ) : (
          <div>
            <button type="button" className="btn btn-sm" disabled={busy} onClick={() => (hasPassword ? setStage({ at: 'password' }) : begin())}>
              Set up
            </button>
          </div>
        )}
        {error && <span className="field-error">{error}</span>}
      </div>
    </div>
  )
}

/** Shown once: the codes that get you in without your phone. */
function RecoveryCodes({ codes, onDone }: { codes: string[]; onDone: () => void }) {
  const [saved, setSaved] = useState(false)
  const [copyFailed, setCopyFailed] = useState(false)
  const text = `TimeCodin recovery codes\n\n${codes.join('\n')}\n\nEach code works once.\n`
  return (
    <div className="twofa-setup">
      <p className="small" style={{ margin: 0 }}>
        Save these somewhere safe. Each gets you in once if you lose your phone. They won’t be shown again.
      </p>
      <ol className="recovery-codes">
        {codes.map((c) => (
          <li key={c}>
            <code>{c}</code>
          </li>
        ))}
      </ol>
      <div className="inline-form">
        <button
          type="button"
          className="btn btn-sm"
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(text)
              setSaved(true)
              setCopyFailed(false)
            } catch {
              setCopyFailed(true)
            }
          }}
        >
          Copy
        </button>
        <a className="btn btn-sm" href={`data:text/plain;charset=utf-8,${encodeURIComponent(text)}`} download="timecodin-recovery-codes.txt" onClick={() => setSaved(true)}>
          Download
        </a>
        <button type="button" className="btn btn-sm btn-primary" disabled={!saved} onClick={onDone}>
          I’ve saved them
        </button>
      </div>
      {copyFailed && <span className="field-error">Couldn’t copy. Download them, or select and copy them yourself.</span>}
    </div>
  )
}

function when(unix: number) {
  const days = Math.floor((Date.now() / 1000 - unix) / 86400)
  if (days < 1) return 'today'
  if (days === 1) return 'yesterday'
  if (days < 30) return `${days} days ago`
  return new Date(unix * 1000).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}

/** Named tokens that can read your time but change nothing: for
 * dashboards, scripts and status bars you don't fully trust. */
export function ReadOnlyTokens() {
  const qc = useQueryClient()
  const list = useQuery({ queryKey: ['tokens'], queryFn: api.tokens })
  const [name, setName] = useState('')
  const [fresh, setFresh] = useState<{ name: string; token: string } | null>(null)
  const [copied, setCopied] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const refresh = () => qc.invalidateQueries({ queryKey: ['tokens'] })

  return (
    <div className="setting">
      <div>
        <h3>Read-only tokens</h3>
        <p>
          For dashboards and scripts. A token can read your stats and export your data, but can’t send time, change settings or sign in. Use it like the API key:{' '}
          <code>Authorization: Bearer tcr_…</code>
        </p>
      </div>
      <div className="setting-control">
        {fresh && (
          <div className="token-fresh">
            <p className="small" style={{ margin: 0 }}>
              Copy the token for <b>{fresh.name}</b> now. It won’t be shown again.
            </p>
            <div className="inline-form">
              <code className="token-value">{fresh.token}</code>
              <button
                type="button"
                className="btn btn-sm"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(fresh.token)
                    setCopied(true)
                  } catch {
                    setError('Couldn’t copy. Select the token and copy it yourself.')
                  }
                }}
              >
                {copied ? 'Copied' : 'Copy'}
              </button>
              <button type="button" className="linklike small muted" onClick={() => setFresh(null)}>
                Done
              </button>
            </div>
          </div>
        )}
        {list.data && list.data.length > 0 && (
          <ul className="token-list">
            {list.data.map((t) => (
              <li key={t.id}>
                <span>
                  <b>{t.name}</b> <span className="muted small">…{t.hint}</span>
                </span>
                <span className="muted small">
                  Made {when(t.created)} · {t.last_used ? `used ${when(t.last_used)}` : 'never used'}
                </span>
                <button
                  type="button"
                  className="linklike small"
                  aria-label={`Revoke ${t.name}`}
                  onClick={async () => {
                    if (!confirm(`Revoke “${t.name}”? Anything using it stops working.`)) return
                    try {
                      await api.deleteToken(t.id)
                      refresh()
                    } catch (err) {
                      setError(message(err))
                    }
                  }}
                >
                  Revoke
                </button>
              </li>
            ))}
          </ul>
        )}
        <form
          className="inline-form"
          onSubmit={async (e) => {
            e.preventDefault()
            setError(null)
            setBusy(true)
            try {
              const r = await api.createToken(name.trim())
              setFresh({ name: r.data.name, token: r.token })
              setCopied(false)
              setName('')
              refresh()
            } catch (err) {
              setError(message(err))
            } finally {
              setBusy(false)
            }
          }}
        >
          <Input value={name} onChange={(e) => setName(e.currentTarget.value)} placeholder="Name, like Grafana" aria-label="Token name" maxLength={60} />
          <button type="submit" className="btn btn-sm" disabled={busy || !name.trim()}>
            Make token
          </button>
        </form>
        {error && <span className="field-error">{error}</span>}
      </div>
    </div>
  )
}
