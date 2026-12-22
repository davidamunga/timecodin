import { useState } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { Input } from '@ui-sdk/react/input'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { Masthead, SectionHead } from '../components/Masthead'
import { VersionSection } from '../components/UpdateNotice'
import { api, ApiError, type AdminUser } from '../lib/api'
import { meQuery } from '../lib/session'

export const Route = createFileRoute('/o/$org/admin')({ component: Admin })

const message = (err: unknown) => (err instanceof ApiError ? err.message : 'Could not reach the server')

function bytes(n: number) {
  const units = ['bytes', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024
    i++
  }
  return `${i === 0 ? n : n.toFixed(n < 10 ? 1 : 0)} ${units[i]}`
}

function seen(unix?: number) {
  if (!unix) return 'Never'
  const days = Math.floor((Date.now() / 1000 - unix) / 86400)
  if (days < 1) return 'Today'
  if (days === 1) return 'Yesterday'
  if (days < 60) return `${days} days ago`
  return new Date(unix * 1000).toLocaleDateString(undefined, { month: 'short', year: 'numeric' })
}

function Admin() {
  const { data: me } = useSuspenseQuery(meQuery)
  const qc = useQueryClient()
  const view = useQuery({ queryKey: ['admin'], queryFn: api.admin, enabled: !!me.admin })
  const [error, setError] = useState<string | null>(null)

  if (!me.admin)
    return (
      <div className="page">
        <Masthead crumbs={[{ label: 'Server' }]} title="Server">
          Only the person who runs this server can open this page.
        </Masthead>
      </div>
    )
  const v = view.data
  const active = v?.users.filter((u) => u.last_seen && Date.now() / 1000 - u.last_seen < 7 * 86400).length ?? 0

  return (
    <div className="page">
      <Masthead crumbs={[{ label: 'Server' }]} title="Server">
        You run this TimeCodin server. Accounts here are everyone’s; change your own from Account.
      </Masthead>

      {v && (
        <dl className="stats">
          <div>
            <dt>Accounts</dt>
            <dd>{v.users.length}</dd>
          </div>
          <div>
            <dt>Active this week</dt>
            <dd>{active}</dd>
          </div>
          <div>
            <dt>Heartbeats</dt>
            <dd>{v.heartbeats.toLocaleString()}</dd>
          </div>
          <div>
            <dt>Database</dt>
            <dd>{bytes(v.disk_bytes)}</dd>
          </div>
        </dl>
      )}

      {v && <VersionSection view={v} />}

      <section className="section">
        <SectionHead title="Signups" />
        <div className="setting">
          <div>
            <h3>Let anyone make an account</h3>
            <p>
              {v?.signup ? 'Anyone who can reach this server can sign up, with a password or an outside sign-in.' : 'Only existing accounts can sign in. Invite people to an organization to bring them in.'}{' '}
              Started {v?.signup_flag ? 'with' : 'without'} <code>-signup</code>; this switch wins.
            </p>
          </div>
          <div className="setting-control">
            <label className="switch-row">
              <Switch
                checked={!!v?.signup}
                disabled={!v}
                onCheckedChange={async (on) => {
                  setError(null)
                  try {
                    await api.setSignup(on)
                    await qc.invalidateQueries({ queryKey: ['admin'] })
                  } catch (err) {
                    setError(message(err))
                  }
                }}
              >
                <SwitchThumb />
              </Switch>
              <span>{v?.signup ? 'Open' : 'Closed'}</span>
            </label>
            {error && <span className="field-error">{error}</span>}
          </div>
        </div>
      </section>

      <section className="section">
        <SectionHead title="Accounts" aside={v && <span className="muted small">{v.admins_flag ? 'Admins set with -admin' : 'The first account is the admin'}</span>} />
        <ul className="admin-users">
          {v?.users.map((u) => <UserRow key={u.id} user={u} />)}
        </ul>
      </section>
    </div>
  )
}

type Action = null | 'password' | 'delete'

function UserRow({ user: u }: { user: AdminUser }) {
  const qc = useQueryClient()
  const [action, setAction] = useState<Action>(null)
  const [confirm, setConfirm] = useState('')
  const [password, setPassword] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const refresh = () => qc.invalidateQueries({ queryKey: ['admin'] })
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

  return (
    <li>
      <div className="admin-user-head">
        <span>
          <b>{u.username}</b>
          {u.you && <span className="tag">You</span>}
          {u.admin && <span className="tag">Admin</span>}
          {u.demo && <span className="tag">Demo</span>}
          {u.two_factor && <span className="tag">2FA</span>}
        </span>
        <span className="muted small">
          {u.heartbeats.toLocaleString()} heartbeats · last seen {seen(u.last_seen).toLowerCase()}
          {u.first_seen ? ` · since ${new Date(u.first_seen * 1000).toLocaleDateString(undefined, { month: 'short', year: 'numeric' })}` : ''}
        </span>
      </div>
      {!u.you && !u.demo && (
        <div className="admin-user-actions">
          {password ? (
            <div className="token-fresh">
              <p className="small" style={{ margin: 0 }}>
                New password for <b>{u.username}</b>. Pass it on privately; it won’t be shown again. They’re signed out everywhere.
              </p>
              <div className="inline-form">
                <code className="token-value">{password}</code>
                <button type="button" className="linklike small muted" onClick={() => setPassword(null)}>
                  Done
                </button>
              </div>
            </div>
          ) : action === 'password' ? (
            <div className="inline-form">
              <span className="small">Give {u.username} a new password and sign them out?</span>
              <button
                type="button"
                className="btn btn-sm"
                disabled={busy}
                onClick={() =>
                  run(async () => {
                    const r = await api.adminResetPassword(u.id)
                    setPassword(r.password)
                    setAction(null)
                  })
                }
              >
                Reset password
              </button>
              <button type="button" className="linklike small muted" onClick={() => setAction(null)}>
                Cancel
              </button>
            </div>
          ) : action === 'delete' ? (
            <form
              className="inline-form"
              onSubmit={(e) => {
                e.preventDefault()
                run(async () => {
                  await api.adminDeleteUser(u.id, confirm)
                  await refresh()
                })
              }}
            >
              <Input autoFocus value={confirm} onChange={(e) => setConfirm(e.currentTarget.value)} placeholder={`Type ${u.username}`} aria-label={`Type ${u.username} to confirm`} style={{ width: '11rem' }} />
              <button type="submit" className="btn btn-sm btn-danger" disabled={busy || confirm !== u.username}>
                Delete account and time
              </button>
              <button type="button" className="linklike small muted" onClick={() => setAction(null)}>
                Cancel
              </button>
            </form>
          ) : (
            <div className="inline-form">
              <button type="button" className="linklike small" onClick={() => setAction('password')}>
                Reset password
              </button>
              {u.two_factor && (
                <button
                  type="button"
                  className="linklike small"
                  disabled={busy}
                  onClick={() => {
                    if (confirm_(`Turn off two-factor sign-in for ${u.username}? Do this only if they lost their phone and recovery codes.`))
                      run(async () => {
                        await api.adminResetTwoFactor(u.id)
                        await refresh()
                      })
                  }}
                >
                  Turn off 2FA
                </button>
              )}
              <button type="button" className="linklike small danger" onClick={() => setAction('delete')}>
                Delete
              </button>
            </div>
          )}
          {error && <span className="field-error">{error}</span>}
        </div>
      )}
    </li>
  )
}

const confirm_ = (text: string) => window.confirm(text)
