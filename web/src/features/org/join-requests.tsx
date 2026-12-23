import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { FormError } from '../../components/ui/feedback'
import { useAction } from '../../hooks/use-action'
import { ApiError, api, type JoinRequest } from '../../lib/api'
import { errorMessage } from '../../lib/errors'
import { joinRequestsQuery, orgsQuery } from '../../lib/queries'

/** Organizations waiting for a yes or no. Joining shows your time to the others in it. */
export function JoinRequests() {
  const { data } = useQuery(joinRequestsQuery)
  if (!data?.length) return null
  return (
    <section className="join-requests" aria-label="Invitations">
      {data.map((r) => (
        <Request key={r.org} r={r} />
      ))}
    </section>
  )
}

const describe = (err: unknown) =>
  err instanceof ApiError && err.status === 404 ? 'This invitation was taken back.' : errorMessage(err)

function Request({ r }: { r: JoinRequest }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [leaving, setLeaving] = useState(false)
  const fold = () => {
    setLeaving(true)
    return new Promise((resolve) => setTimeout(resolve, 200))
  }
  const refresh = [joinRequestsQuery.queryKey]
  const accept = useAction(() => api.acceptRequest(r.org), {
    onSuccess: async () => {
      await qc.fetchQuery({ ...orgsQuery, staleTime: 0 })
      await Promise.all([fold(), navigate({ to: '/o/$org', params: { org: r.org } })])
    },
    refresh,
    describe,
  })
  const decline = useAction(() => api.declineRequest(r.org), { onSuccess: fold, refresh, describe })
  const busy = accept.busy || decline.busy
  return (
    <div className="join-fold" data-leaving={leaving || undefined}>
      <div>
        <div className="join-request">
          <div>
            <p>
              <b>{r.invited_by || 'Someone'}</b> invited you to join <b>{r.org_name}</b>{' '}
              <span className="muted">({r.org})</span>
              {r.role !== 'member' && ` as ${r.role}`}.
            </p>
            <p className="muted small">If you join, its members can see your coding time and projects.</p>
            <FormError>{accept.error ?? decline.error}</FormError>
          </div>
          <span className="row-actions">
            <Button size="small" disabled={busy} onClick={() => accept.run()}>
              Join
            </Button>
            <Button variant="ghost" size="small" disabled={busy} onClick={() => decline.run()}>
              Decline
            </Button>
          </span>
        </div>
      </div>
    </div>
  )
}
