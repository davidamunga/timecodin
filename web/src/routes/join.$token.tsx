import { useState } from 'react'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '../lib/api'
import { meQuery } from '../lib/session'
import { Wordmark } from '../components/Logo'

export const Route = createFileRoute('/join/$token')({ component: Join })

function Join() {
  const { token } = Route.useParams()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const invite = useQuery({ queryKey: ['invite', token], queryFn: () => api.peekInvite(token), retry: false })
  const me = useQuery({ ...meQuery, retry: false })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const here = `/join/${token}`

  const inv = invite.data
  const name = inv?.org?.name ?? 'an organization'

  return (
    <main className="auth">
      <section className="auth-form" aria-labelledby="join-title">
        <span className="wordmark" aria-label="TimeCodin">
          <Wordmark />
        </span>
        {invite.isPending || me.isPending ? (
          <p className="muted">Checking the invite…</p>
        ) : invite.isError ? (
          <div className="auth-head">
            <h1 id="join-title">Invite not found</h1>
            <p>This link is not valid. Ask for a new one.</p>
          </div>
        ) : !inv!.usable ? (
          <div className="auth-head">
            <h1 id="join-title">Invite no longer works</h1>
            <p>
              {inv!.reason ? inv!.reason.charAt(0).toUpperCase() + inv!.reason.slice(1) : 'It cannot be used.'}. Ask {inv!.invited_by || 'an admin'} of{' '}
              {name} for a new one.
            </p>
          </div>
        ) : (
          <>
            <div className="auth-head">
              <h1 id="join-title">Join {name}</h1>
              <p>
                {inv!.invited_by ? `${inv!.invited_by} invited you` : 'You are invited'} as {inv!.role === 'admin' ? 'an admin' : 'a member'}. Your
                time stays yours; the organization sees totals on its leaderboard.
              </p>
            </div>
            {me.data ? (
              <>
                <button
                  type="button"
                  className="btn btn-primary"
                  disabled={busy}
                  onClick={async () => {
                    setBusy(true)
                    setError(null)
                    try {
                      const r = await api.acceptInvite(token)
                      await qc.invalidateQueries({ queryKey: ['orgs'] })
                      navigate({ to: '/o/$org', params: { org: r.org.slug } })
                    } catch (err) {
                      setError(err instanceof ApiError ? err.message : 'Could not reach the server')
                      setBusy(false)
                    }
                  }}
                >
                  {busy ? 'Joining…' : `Join as ${me.data.username}`}
                </button>
                {error && (
                  <p role="alert" className="field-error">
                    {error}
                  </p>
                )}
              </>
            ) : (
              <>
                <Link to="/login" search={{ next: here }} className="btn btn-primary">
                  Sign in to join
                </Link>
                <p className="auth-foot muted small">
                  New here? Choose <b>Sign up</b> on the next page; you’ll come straight back to this invite.
                </p>
              </>
            )}
          </>
        )}
      </section>
    </main>
  )
}
