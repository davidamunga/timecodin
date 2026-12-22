import { useState, type ReactNode } from 'react'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { PasswordInput, PasswordInputControl, PasswordInputToggle } from '@ui-sdk/react/password-input'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { Masthead, SectionHead } from '../components/Masthead'
import { CopyLine } from '../components/CopyLine'
import { InstallCommand } from '../components/Connect'
import { DigestSettings, GoalSettings } from '../components/Goals'
import { ManualTime, ProjectRules } from '../components/Rules'
import { ReadOnlyTokens, SignInMethods, TwoFactorSetting } from '../components/Security'
import { api, ApiError, type AccountEmail, type Forward } from '../lib/api'
import { meQuery } from '../lib/session'
import { createPasskey, deviceName, passkeyError, passkeysWork } from '../lib/passkey'
import { LinesSkeleton } from '../components/Loading'

export const Route = createFileRoute('/o/$org/account')({ component: Account })

const accountQuery = { queryKey: ['account'], queryFn: api.account }

function Account() {
  const { data: me } = useSuspenseQuery(meQuery)
  const { org } = Route.useParams()
  const { data: account } = useQuery(accountQuery)
  const hasPassword = account?.has_password ?? true

  return (
    <div className="page">
      <Masthead crumbs={[{ label: 'Account' }]} title="Account">
        Signed in as <b>{me.username}</b>.
        {me.admin && (
          <>
            {' '}
            You run this server:{' '}
            <Link to="/o/$org/admin" params={{ org }}>
              accounts and signups
            </Link>
            .
          </>
        )}
      </Masthead>

      <section>
        <SectionHead title="Editor connection" />
        <Computers />
        <ApiKey hasPassword={hasPassword} />
        <ReadOnlyTokens />
      </section>

      <section className="section">
        <SectionHead title="Goals and streak" />
        <GoalSettings />
      </section>

      <section className="section">
        <SectionHead title="Projects and rules" />
        <ProjectRules />
      </section>

      <section className="section">
        <SectionHead title="Manual time" />
        <ManualTime />
      </section>

      <section className="section">
        <SectionHead title="Weekly digest" />
        <DigestSettings />
      </section>

      <section className="section">
        <SectionHead title="Public profile" />
        <PublicSettings username={me.username} />
      </section>

      <section className="section">
        <SectionHead title="Send time to another server" />
        <Forwarding />
      </section>

      <section className="section">
        <SectionHead title="Your data" />
        <YourData />
      </section>

      <section className="section">
        <SectionHead title="Security" />
        {account && (account.can_email || account.email.email || account.email.pending) && (
          <EmailSetting email={account.email} canEmail={account.can_email} bounced={account.bounced} />
        )}
        {account && account.can_email && account.email.email && (
          <WeeklyReportSetting on={account.weekly_report} />
        )}
        <ChangePassword hasPassword={hasPassword} />
        <TwoFactorSetting hasPassword={hasPassword} />
        <Passkeys />
        <SignInMethods />
        <Sessions />
      </section>

      <DeleteAccount username={me.username} hasPassword={hasPassword} />
    </div>
  )
}

function errorText(err: unknown) {
  return err instanceof ApiError ? err.message : 'Could not reach the server'
}

function Secret({ label, value, onChange, autoComplete = 'current-password' }: { label: ReactNode; value: string; onChange: (v: string) => void; autoComplete?: string }) {
  return (
    <Field>
      <FieldLabel>{label}</FieldLabel>
      <PasswordInput value={value} onValueChange={(v: string) => onChange(v)} autoComplete={autoComplete}>
        <PasswordInputControl />
        <PasswordInputToggle aria-label="Show password" />
      </PasswordInput>
    </Field>
  )
}

/** Each computer signed in through the browser has a key of its own, so one
 * lost laptop is revoked without touching the others. */
function Computers() {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['computers'], queryFn: api.computers })
  const [error, setError] = useState<string | null>(null)
  return (
    <div className="setting">
      <div>
        <h3>Computers</h3>
        <p>
          Each computer you allow in the browser gets a key of its own. A
          computer’s key can send time and read it in your editor, nothing else. Revoke one you no longer use.
        </p>
      </div>
      <div className="setting-control" style={{ display: 'grid', gap: '0.8rem' }}>
        {q.isPending ? (
          <LinesSkeleton />
        ) : q.data?.length ? (
          <ul className="invite-list" aria-label="Signed-in computers">
            {q.data!.map((c) => (
              <li key={c.id}>
                <span>
                  {c.name}
                  <span className="muted small">
                    {' '}
                    · key …{c.hint} · {c.last_used ? `used ${ago(c.last_used)}` : 'not used yet'} · added {ago(c.created)}
                  </span>
                </span>
                <button
                  type="button"
                  className="btn btn-quiet btn-sm"
                  onClick={async () => {
                    setError(null)
                    try {
                      await api.deleteComputer(c.id)
                      qc.invalidateQueries({ queryKey: ['computers'] })
                    } catch (err) {
                      setError(errorText(err))
                    }
                  }}
                >
                  Revoke
                </button>
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted small" style={{ margin: 0 }}>
            No computers yet.
          </p>
        )}
        {error && (
          <p role="alert" className="field-error">
            {error}
          </p>
        )}
        <details>
          <summary>Add a computer</summary>
          <InstallCommand />
          <p className="muted small">
            Already have the program there? Run <code>timecodin login -server {window.location.origin}</code>.
          </p>
        </details>
      </div>
    </div>
  )
}

/** The key is stored hashed, so it cannot be shown again: replacing it is the
 * way to recover a lost key or retire a leaked one. */
function ApiKey({ hasPassword }: { hasPassword: boolean }) {
  const [open, setOpen] = useState(false)
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [key, setKey] = useState<string | null>(null)
  const snippet = `timecodin login -server ${window.location.origin} -paste`

  return (
    <div className="setting">
      <div>
        <h3>Account API key</h3>
        <p>
          For WakaTime plugins and anything else you set up by hand. <code>timecodin login</code> doesn’t need it: it
          signs in through the browser and gets a key of its own. This key is stored hashed and can’t be shown again;
          if you lost it, or it leaked, make a new one. The old key stops working straight away.
        </p>
      </div>
      <div className="setting-control" style={{ display: 'grid', gap: '0.8rem' }}>
        {key ? (
          <>
            <span className="label">New key. To use it with timecodin, run this and paste the key when it asks:</span>
            <CopyLine label="Command" text={snippet} />
            <CopyLine label="New API key" text={key} />
            <div>
              <button type="button" className="btn btn-quiet btn-sm" onClick={() => (setKey(null), setOpen(false))}>
                Done
              </button>
            </div>
            <p className="role-note">This is the only time it is shown.</p>
          </>
        ) : !open ? (
          <div>
            <button type="button" className="btn" onClick={() => setOpen(true)}>
              Make a new key
            </button>
          </div>
        ) : (
          <form
            style={{ display: 'grid', gap: '0.8rem' }}
            onSubmit={async (e) => {
              e.preventDefault()
              setBusy(true)
              setError(null)
              try {
                const r = await api.rotateKey(password)
                setKey(r.api_key)
                setPassword('')
              } catch (err) {
                setError(errorText(err))
              } finally {
                setBusy(false)
              }
            }}
          >
            {hasPassword && <Secret label="Current password" value={password} onChange={setPassword} />}
            <div style={{ display: 'flex', gap: '0.6rem', alignItems: 'center' }}>
              <button type="submit" className="btn btn-primary btn-sm" disabled={busy || (hasPassword && !password)}>
                {busy ? 'Replacing…' : 'Replace key'}
              </button>
              <button type="button" className="btn btn-quiet btn-sm" onClick={() => (setOpen(false), setError(null))}>
                Cancel
              </button>
            </div>
            {error && (
              <p role="alert" className="field-error">
                {error}
              </p>
            )}
          </form>
        )}
      </div>
    </div>
  )
}

function PublicSettings({ username }: { username: string }) {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['profile'], queryFn: api.profile })
  const p = q.data ?? { public: false, show_projects: false }
  const [error, setError] = useState<string | null>(null)
  const [copied, setCopied] = useState(false)
  const origin = window.location.origin
  const badge = `${origin}/api/public/users/${username}/badge.svg`
  const page = `${origin}/u/${username}`
  const markdown = `[![Coding time](${badge})](${page})`

  const save = async (next: typeof p) => {
    setError(null)
    qc.setQueryData(['profile'], next)
    try {
      qc.setQueryData(['profile'], await api.setProfile(next))
    } catch (err) {
      qc.setQueryData(['profile'], p)
      setError(errorText(err))
    }
  }

  return (
    <>
      <div className="setting">
        <div>
          <h3>Share my coding time</h3>
          <p>
            Turns on a public page and a README badge with your totals, languages and editors. Nothing is public until you switch this on.
          </p>
        </div>
        <div className="setting-control" style={{ display: 'grid', gap: '0.7rem' }}>
          <label className="switch-line">
            <Switch checked={p.public} disabled={q.isPending} onCheckedChange={(v) => save({ public: v, show_projects: v && p.show_projects })}>
              <SwitchThumb />
            </Switch>
            {p.public ? 'Public' : 'Private'}
          </label>
          {p.public && (
            <label className="check">
              <input type="checkbox" checked={p.show_projects} onChange={(e) => save({ ...p, show_projects: e.currentTarget.checked })} />
              <span>Also show project names</span>
            </label>
          )}
          {error && <span className="field-error">{error}</span>}
        </div>
      </div>
      {p.public && (
        <div className="setting">
          <div>
            <h3>Badge</h3>
            <p>
              Paste this into a README. Add <code>?days=7</code> or <code>?days=365</code> for another period
              {p.show_projects ? (
                <>
                  , or <code>?project=name</code> for one project
                </>
              ) : null}
              . Your page is at{' '}
              <a href={page} target="_blank" rel="noreferrer">
                /u/{username}
              </a>
              .
            </p>
          </div>
          <div className="setting-control" style={{ display: 'grid', gap: '0.7rem' }}>
            <img src={badge} alt="Your coding time badge" style={{ justifySelf: 'start' }} />
            <pre className="plain-input" style={{ margin: 0, whiteSpace: 'pre-wrap', wordBreak: 'break-all', fontSize: 'var(--step--1)' }}>
              {markdown}
            </pre>
            <button
              type="button"
              className="btn btn-sm"
              style={{ justifySelf: 'start' }}
              onClick={async () => {
                await navigator.clipboard.writeText(markdown)
                setCopied(true)
              }}
            >
              {copied ? 'Copied' : 'Copy Markdown'}
            </button>
          </div>
        </div>
      )}
    </>
  )
}

const ago = (unix: number) => {
  const s = Math.max(0, Date.now() / 1000 - unix)
  if (s < 90) return 'just now'
  if (s < 3600) return `${Math.round(s / 60)} min ago`
  if (s < 86400) return `${Math.round(s / 3600)} h ago`
  return dateFmt.format(unix * 1000)
}

/** Copies every heartbeat to a second WakaTime-compatible server, so a
 * private local install can still feed a team's hosted leaderboard. */
function Forwarding() {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['forward'], queryFn: api.forward, refetchInterval: 15_000 })
  const f = q.data?.forward ?? null
  const [editing, setEditing] = useState(false)
  const set = (next: Forward | null) => qc.setQueryData(['forward'], { forward: next })

  if (q.isPending) return <LinesSkeleton />
  if (!f || editing) return <ForwardForm current={f} onDone={(next) => (next && set(next), setEditing(false))} />

  const host = f.url.replace(/\/api\/v1$/, '')
  return (
    <div className="setting">
      <div>
        <h3>Sending to {host.replace(/^https?:\/\//, '')}</h3>
        <p>
          {f.last_error ? (
            <span className="field-error">Last attempt failed: {f.last_error}. It will retry.</span>
          ) : f.enabled ? (
            f.last_ok ? (
              <>
                {f.sent.toLocaleString()} heartbeats sent, last {ago(f.last_ok)}. New activity goes out within a minute.
              </>
            ) : (
              'Waiting for new activity.'
            )
          ) : (
            'Paused. Nothing is sent until you resume; activity in the meantime is sent when you do.'
          )}{' '}
          Key ending <code>{f.key_hint}</code>.
        </p>
      </div>
      <div className="setting-control" style={{ display: 'flex', flexWrap: 'wrap', gap: '0.6rem', alignContent: 'start' }}>
        <button type="button" className="btn btn-sm" onClick={async () => set((await api.toggleForward(!f.enabled)).forward)}>
          {f.enabled ? 'Pause' : 'Resume'}
        </button>
        <button type="button" className="btn btn-quiet btn-sm" onClick={() => setEditing(true)}>
          Change
        </button>
        <button
          type="button"
          className="btn btn-quiet btn-sm"
          onClick={async () => {
            await api.deleteForward()
            set(null)
          }}
        >
          Stop sending
        </button>
      </div>
    </div>
  )
}

function ForwardForm({ current, onDone }: { current: Forward | null; onDone: (f: Forward | null) => void }) {
  const [url, setUrl] = useState(current?.url.replace(/\/api\/v1$/, '') ?? '')
  const [key, setKey] = useState('')
  const [history, setHistory] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  return (
    <div className="setting">
      <div>
        <h3>Forward heartbeats</h3>
        <p>
          Keep everything here and also send a copy to your team’s TimeCodin, or to wakatime.com. Use your API key from that server. It is
          checked before saving.
        </p>
      </div>
      <form
        className="setting-control"
        style={{ display: 'grid', gap: '0.8rem' }}
        onSubmit={async (e) => {
          e.preventDefault()
          setBusy(true)
          setError(null)
          try {
            onDone((await api.setForward({ url, api_key: key, history })).forward)
          } catch (err) {
            setError(errorText(err))
          } finally {
            setBusy(false)
          }
        }}
      >
        <Field>
          <FieldLabel>Server address</FieldLabel>
          <Input placeholder="https://timecodin.example.com" value={url} onChange={(e) => setUrl(e.currentTarget.value)} autoComplete="url" />
        </Field>
        <Secret label="API key on that server" value={key} onChange={setKey} autoComplete="off" />
        <label className="check">
          <input type="checkbox" checked={history} onChange={(e) => setHistory(e.currentTarget.checked)} />
          <span>Also send everything recorded so far</span>
        </label>
        <div style={{ display: 'flex', gap: '0.6rem', alignItems: 'center' }}>
          <button type="submit" className="btn btn-primary btn-sm" disabled={busy || !url.trim() || !key.trim()}>
            {busy ? 'Checking…' : 'Start sending'}
          </button>
          {current && (
            <button type="button" className="btn btn-quiet btn-sm" onClick={() => onDone(null)}>
              Cancel
            </button>
          )}
        </div>
        {error && (
          <p role="alert" className="field-error" style={{ margin: 0 }}>
            {error}
          </p>
        )}
      </form>
    </div>
  )
}

const dateFmt = new Intl.DateTimeFormat(undefined, { year: 'numeric', month: 'short', day: 'numeric' })

function YourData() {
  const qc = useQueryClient()
  const stats = useQuery({ queryKey: ['data-stats'], queryFn: api.dataStats })
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const n = stats.data?.heartbeats ?? 0

  return (
    <>
      <div className="setting">
        <div>
          <h3>Import from WakaTime</h3>
          <p>
            Bring your history with you. On wakatime.com go to Settings, Account, <i>Export my data</i>, choose heartbeats, and upload the
            file here. A TimeCodin export works too, and brings its project rules, manual time and agent activity along. Importing the same file twice adds nothing.
          </p>
        </div>
        <div className="setting-control" style={{ display: 'grid', gap: '0.6rem' }}>
          <label className={`btn${busy ? ' is-busy' : ''}`} style={{ justifySelf: 'start' }} aria-disabled={busy}>
            {busy ? 'Importing…' : 'Choose file'}
            <input
              type="file"
              accept=".json,application/json"
              hidden
              disabled={busy}
              onChange={async (e) => {
                const file = e.currentTarget.files?.[0]
                e.currentTarget.value = ''
                if (!file) return
                setBusy(true)
                setError(null)
                setResult(null)
                try {
                  const r = await api.importData(file)
                  const n = (v: number) => v.toLocaleString()
                  const why = [
                    r.duplicates ? `${n(r.duplicates)} already here` : '',
                    r.invalid ? `${n(r.invalid)} incomplete` : '',
                  ].filter(Boolean)
                  const extra = (label: string, x?: { added: number; skipped: number }) =>
                    x && x.added + x.skipped > 0 ? ` ${label}: added ${n(x.added)}${x.skipped ? `, ${n(x.skipped)} already here or not valid` : ''}.` : ''
                  setResult(
                    (r.read > 0
                      ? `Read ${n(r.read)} heartbeats: added ${n(r.stored)}` + (r.skipped ? `, skipped ${n(r.skipped)} (${why.join(', ')})` : '') + '.'
                      : '') +
                      extra('Rules', r.rules) +
                      extra('Manual entries', r.manual_entries) +
                      extra('Agent events', r.agent_events),
                  )
                  // Every chart may change.
                  qc.invalidateQueries()
                } catch (err) {
                  setError(errorText(err))
                } finally {
                  setBusy(false)
                }
              }}
            />
          </label>
          {result && (
            <p className="muted small" role="status" style={{ margin: 0 }}>
              {result}
            </p>
          )}
          {error && (
            <p role="alert" className="field-error" style={{ margin: 0 }}>
              {error}
            </p>
          )}
        </div>
      </div>
      <div className="setting">
        <div>
          <h3>Export</h3>
          <p>
            {n > 0 && stats.data
              ? `${n.toLocaleString()} heartbeats, ${dateFmt.format(stats.data.first * 1000)} to ${dateFmt.format(stats.data.last * 1000)}.`
              : 'Nothing recorded yet.'}{' '}
            Download everything as one JSON file you can keep, inspect, or import into another TimeCodin server: heartbeats, project rules,
            manual time and coding agent activity.
          </p>
        </div>
        <div className="setting-control" style={{ display: 'grid' }}>
          <a className="btn" href="/api/account/export" download style={{ justifySelf: 'start' }}>
            Download export
          </a>
        </div>
      </div>
    </>
  )
}

function WeeklyReportSetting({ on }: { on: boolean }) {
  const qc = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [note, setNote] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const run = async (what: () => Promise<unknown>, done: string | null) => {
    setBusy(true)
    setError(null)
    setNote(null)
    try {
      await what()
      setNote(done)
      await qc.invalidateQueries({ queryKey: ['account'] })
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="setting">
      <div>
        <h3>Weekly report</h3>
        <p>Last week’s coding time, top projects and goals, sent to your email on Monday morning. Skipped after a week with no coding.</p>
      </div>
      <div className="setting-control" style={{ display: 'grid', gap: '0.8rem' }}>
        <label style={{ display: 'flex', gap: '0.6rem', alignItems: 'center' }}>
          <Switch checked={on} disabled={busy} onCheckedChange={(v) => run(() => api.setWeeklyReport(v), null)}>
            <SwitchThumb />
          </Switch>
          <span>{on ? 'On' : 'Off'}</span>
        </label>
        {on && (
          <button
            type="button"
            className="btn btn-sm btn-quiet"
            style={{ justifySelf: 'start' }}
            disabled={busy}
            onClick={() => run(api.sendTestReport, 'On its way. It can take a minute to arrive.')}
          >
            Send last week’s now
          </button>
        )}
        {note && (
          <span className="muted small" role="status">
            {note}
          </span>
        )}
        {error && (
          <p role="alert" className="field-error">
            {error}
          </p>
        )}
      </div>
    </div>
  )
}

function EmailSetting({ email, canEmail, bounced }: { email: AccountEmail; canEmail: boolean; bounced: string }) {
  const qc = useQueryClient()
  const [addr, setAddr] = useState('')
  const [editing, setEditing] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [note, setNote] = useState<string | null>(null)
  const run = async (what: () => Promise<unknown>, done: string) => {
    setBusy(true)
    setError(null)
    setNote(null)
    try {
      await what()
      setNote(done)
      setEditing(false)
      setAddr('')
      await qc.invalidateQueries({ queryKey: ['account'] })
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  const showForm = canEmail && (editing || (!email.email && !email.pending))

  return (
    <div className="setting">
      <div>
        <h3>Email</h3>
        <p>For password reset links, invites, security notices and the reports you choose. It isn’t shown to anyone.</p>
      </div>
      <div className="setting-control" style={{ display: 'grid', gap: '0.8rem' }}>
        {email.email && (
          <p style={{ margin: 0 }}>
            <b>{email.email}</b> <span className="muted small">confirmed</span>
          </p>
        )}
        {email.email && bounced && (
          <p role="alert" className="field-error" style={{ margin: 0 }}>
            Email to this address bounced, so TimeCodin stopped sending to it. The mail server said: {bounced}{' '}
            <button type="button" className="btn btn-sm btn-quiet" disabled={busy} onClick={() => run(api.retryBounced, 'TimeCodin will send to it again.')}>
              Try again
            </button>
          </p>
        )}
        {email.pending && (
          <p className="small" style={{ margin: 0 }}>
            Waiting for you to open the link sent to <b>{email.pending}</b>.{' '}
            {canEmail && (
              <button type="button" className="btn btn-sm btn-quiet" disabled={busy} onClick={() => run(api.resendEmail, 'Sent it again.')}>
                Send it again
              </button>
            )}
          </p>
        )}
        {showForm ? (
          <form
            style={{ display: 'grid', gap: '0.8rem' }}
            onSubmit={(e) => {
              e.preventDefault()
              run(() => api.setEmail(addr.trim()), 'Check your inbox for a link to confirm it.')
            }}
          >
            <Field>
              <FieldLabel>{email.email ? 'New email' : 'Email'}</FieldLabel>
              <Input type="email" value={addr} onChange={(e) => setAddr(e.target.value)} autoComplete="email" placeholder="you@example.com" />
            </Field>
            <div style={{ display: 'flex', gap: '0.8rem', alignItems: 'center' }}>
              <button type="submit" className="btn btn-sm" disabled={busy || !addr.includes('@')}>
                {busy ? 'Sending…' : 'Send a link to confirm'}
              </button>
              {editing && (
                <button type="button" className="btn btn-sm btn-quiet" onClick={() => setEditing(false)}>
                  Cancel
                </button>
              )}
            </div>
          </form>
        ) : (
          <div style={{ display: 'flex', gap: '0.8rem', alignItems: 'center' }}>
            {canEmail && (
              <button type="button" className="btn btn-sm" onClick={() => setEditing(true)}>
                Change
              </button>
            )}
            <button type="button" className="btn btn-sm btn-quiet" disabled={busy} onClick={() => run(api.deleteEmail, 'Removed.')}>
              Remove
            </button>
          </div>
        )}
        {note && (
          <span className="muted small" role="status">
            {note}
          </span>
        )}
        {error && (
          <p role="alert" className="field-error">
            {error}
          </p>
        )}
      </div>
    </div>
  )
}

function ChangePassword({ hasPassword }: { hasPassword: boolean }) {
  const qc = useQueryClient()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState(false)
  const short = next.length > 0 && next.length < 8

  return (
    <div className="setting">
      <div>
        <h3>{hasPassword ? 'Password' : 'Set a password'}</h3>
        <p>
          {hasPassword
            ? 'Changing it signs you out on every other device.'
            : 'This account signs in with its API key. Add a password to sign in with your username instead.'}
        </p>
      </div>
      <form
        className="setting-control"
        style={{ display: 'grid', gap: '0.8rem' }}
        onSubmit={async (e) => {
          e.preventDefault()
          setBusy(true)
          setError(null)
          setDone(false)
          try {
            await api.changePassword(current, next)
            setCurrent('')
            setNext('')
            setDone(true)
            qc.invalidateQueries({ queryKey: ['account'] })
          } catch (err) {
            setError(errorText(err))
          } finally {
            setBusy(false)
          }
        }}
      >
        {hasPassword && <Secret label="Current password" value={current} onChange={setCurrent} />}
        <Secret label="New password" value={next} onChange={setNext} autoComplete="new-password" />
        {short && <span className="field-error">At least 8 characters.</span>}
        <div style={{ display: 'flex', gap: '0.8rem', alignItems: 'center' }}>
          <button type="submit" className="btn btn-sm" disabled={busy || next.length < 8 || (hasPassword && !current)}>
            {busy ? 'Saving…' : hasPassword ? 'Change password' : 'Set password'}
          </button>
          {done && (
            <span className="muted small" role="status">
              Saved.
            </span>
          )}
        </div>
        {error && (
          <p role="alert" className="field-error">
            {error}
          </p>
        )}
      </form>
    </div>
  )
}

function Passkeys() {
  const qc = useQueryClient()
  const cfg = useQuery({ queryKey: ['config'], queryFn: api.config })
  const q = useQuery({ queryKey: ['passkeys'], queryFn: api.passkeys })
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const can = cfg.data?.passkeys && passkeysWork()

  const add = async () => {
    setBusy(true)
    setError(null)
    try {
      const { ceremony, options } = await api.beginPasskey()
      const credential = await createPasskey(options)
      await api.addPasskey(ceremony, name.trim() || guessName(), credential)
      setName('')
      qc.invalidateQueries({ queryKey: ['passkeys'] })
    } catch (err) {
      setError(err instanceof ApiError ? err.message : passkeyError(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="setting">
      <div>
        <h3>Passkeys</h3>
        <p>
          Sign in with your fingerprint, face or device PIN instead of a password. A passkey only works on this site,
          so a lookalike page can’t take it, and it counts as two steps on its own.
        </p>
      </div>
      <div className="setting-control" style={{ display: 'grid', gap: '0.8rem' }}>
        {q.isPending ? (
          <LinesSkeleton />
        ) : (
          (q.data?.length ?? 0) > 0 && (
            <ul className="invite-list" aria-label="Passkeys">
              {q.data!.map((p) => (
                <li key={p.id}>
                  <span>
                    {p.name}
                    <span className="muted small">
                      {' '}
                      · {p.last_used ? `used ${ago(p.last_used)}` : 'not used yet'} · added {ago(p.created)}
                    </span>
                  </span>
                  <button
                    type="button"
                    className="btn btn-quiet btn-sm"
                    onClick={async () => {
                      setError(null)
                      try {
                        await api.deletePasskey(p.id)
                        qc.invalidateQueries({ queryKey: ['passkeys'] })
                      } catch (err) {
                        setError(errorText(err))
                      }
                    }}
                  >
                    Remove
                  </button>
                </li>
              ))}
            </ul>
          )
        )}
        {can ? (
          <form
            style={{ display: 'flex', gap: '0.6rem' }}
            onSubmit={(e) => {
              e.preventDefault()
              add()
            }}
          >
            <Input
              value={name}
              onChange={(e) => setName(e.currentTarget.value)}
              placeholder={`Name, like ${guessName()}`}
              aria-label="Passkey name"
              maxLength={60}
            />
            <button type="submit" className="btn btn-sm" disabled={busy}>
              Add a passkey
            </button>
          </form>
        ) : (
          cfg.data && (
            <p className="muted small" style={{ margin: 0 }}>
              {cfg.data.passkeys
                ? 'This browser can’t make passkeys.'
                : 'Passkeys need this server on https with -public-url set, or opened at localhost.'}
            </p>
          )
        )}
        {error && (
          <p role="alert" className="field-error">
            {error}
          </p>
        )}
      </div>
    </div>
  )
}

/** A name for a new passkey, from where it is being made. */
function guessName() {
  if (typeof navigator === 'undefined') return 'Passkey'
  const ua = navigator.userAgent
  return /iPhone/.test(ua) ? 'iPhone' : /iPad/.test(ua) ? 'iPad' : /Android/.test(ua) ? 'Android phone' : /Mac/.test(ua) ? 'Mac' : /Windows/.test(ua) ? 'Windows PC' : 'Passkey'
}

function Sessions() {
  const qc = useQueryClient()
  const q = useQuery({ queryKey: ['sessions'], queryFn: api.sessions })
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const others = (q.data ?? []).filter((s) => !s.current).length
  const run = async (fn: () => Promise<void>) => {
    setBusy(true)
    setError(null)
    try {
      await fn()
      qc.invalidateQueries({ queryKey: ['sessions'] })
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="setting">
      <div>
        <h3>Signed-in browsers</h3>
        <p>
          Every browser signed in to your account. Sign out one you don’t recognize, then change your password.
          Computers in your editor have their own list above.
        </p>
      </div>
      <div className="setting-control" style={{ display: 'grid', gap: '0.8rem' }}>
        {q.isPending ? (
          <LinesSkeleton />
        ) : (
          <ul className="invite-list" aria-label="Signed-in browsers">
            {q.data!.map((s) => (
              <li key={s.id}>
                <span>
                  {deviceName(s.agent ?? '')}
                  <span className="muted small">
                    {' '}
                    {s.current ? '· this browser' : s.last_seen ? `· active ${ago(s.last_seen)}` : ''}
                    {s.ip ? ` · from ${s.ip}` : ''}
                    {s.created ? ` · signed in ${ago(s.created)}` : ''}
                  </span>
                </span>
                {!s.current && (
                  <button type="button" className="btn btn-quiet btn-sm" disabled={busy} onClick={() => run(() => api.endSession(s.id))}>
                    Sign out
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
        {others > 1 && (
          <div>
            <button type="button" className="btn btn-sm" disabled={busy} onClick={() => run(api.revokeSessions)}>
              Sign out all other browsers
            </button>
          </div>
        )}
        {error && <span className="field-error">{error}</span>}
      </div>
    </div>
  )
}

function DeleteAccount({ username, hasPassword }: { username: string; hasPassword: boolean }) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [confirm, setConfirm] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  return (
    <form
      className="danger-zone"
      onSubmit={async (e) => {
        e.preventDefault()
        setBusy(true)
        setError(null)
        try {
          await api.deleteAccount(password, confirm)
        } catch (err) {
          setBusy(false)
          return setError(errorText(err))
        }
        qc.clear()
        navigate({ to: '/login' })
      }}
    >
      <h3>Delete account</h3>
      <p className="small">
        Removes your account, your personal workspace and all your recorded time, and takes you off every organization. If you are the only
        owner of an organization, hand it over or delete it first. This cannot be undone.
      </p>
      <Field>
        <FieldLabel>
          Type <code>{username}</code> to confirm
        </FieldLabel>
        <Input autoComplete="off" value={confirm} onChange={(e) => setConfirm(e.currentTarget.value)} style={{ maxWidth: '20rem' }} />
      </Field>
      {hasPassword && (
        <div style={{ maxWidth: '20rem' }}>
          <Secret label="Current password" value={password} onChange={setPassword} />
        </div>
      )}
      <div style={{ display: 'flex', gap: '1rem', alignItems: 'center' }}>
        <button type="submit" className="btn btn-danger" disabled={confirm !== username || (hasPassword && !password) || busy}>
          {busy ? 'Deleting…' : 'Delete account'}
        </button>
        {error && <span className="field-error">{error}</span>}
      </div>
    </form>
  )
}
