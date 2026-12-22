import { useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError, type JoinRequest } from '../lib/api'
import { orgsQuery } from '../lib/session'

const requestsQuery = { queryKey: ['join-requests'], queryFn: api.myRequests }

/** Organizations waiting for a yes or no. Joining shows your time to the others in it. */
export function JoinRequests() {
  const { data } = useQuery(requestsQuery)
  if (!data?.length) return null
  return (
    <section className="join-requests" aria-label="Invitations">
      {data.map((r) => (
        <Request key={r.org} r={r} />
      ))}
    </section>
  )
}

function Request({ r }: { r: JoinRequest }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [error, setError] = useState<string | null>(null)
  const fail = (err: unknown) => {
    setError(err instanceof ApiError && err.status === 404 ? 'This invitation was taken back.' : err instanceof ApiError ? err.message : 'Something went wrong')
  }
  const accept = useMutation({
    mutationFn: () => api.acceptRequest(r.org),
    onSuccess: async () => {
      await qc.fetchQuery({ ...orgsQuery, staleTime: 0 })
      qc.invalidateQueries({ queryKey: requestsQuery.queryKey })
      navigate({ to: '/o/$org', params: { org: r.org } })
    },
    onError: fail,
  })
  const decline = useMutation({
    mutationFn: () => api.declineRequest(r.org),
    onSuccess: () => qc.invalidateQueries({ queryKey: requestsQuery.queryKey }),
    onError: fail,
  })
  const busy = accept.isPending || decline.isPending
  return (
    <div className="join-request">
      <div>
        <p>
          <b>{r.invited_by || 'Someone'}</b> invited you to join <b>{r.org_name}</b> <span className="muted">({r.org})</span>
          {r.role !== 'member' && ` as ${r.role}`}.
        </p>
        <p className="muted small">If you join, its members can see your coding time and projects.</p>
        {error && (
          <p role="alert" className="field-error">
            {error}
          </p>
        )}
      </div>
      <span className="row-actions">
        <button type="button" className="btn btn-primary btn-sm" disabled={busy} onClick={() => accept.mutate()}>
          Join
        </button>
        <button type="button" className="btn btn-quiet btn-sm" disabled={busy} onClick={() => decline.mutate()}>
          Decline
        </button>
      </span>
    </div>
  )
}
