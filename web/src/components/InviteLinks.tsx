import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import { api, ApiError, type Role } from '../lib/api'
import { SectionHead } from './Masthead'

const dateFmt = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric' })

/** Links that let people join without an admin knowing their username. */
export function InviteLinks({ slug, viewerRole }: { slug: string; viewerRole: Role }) {
  const qc = useQueryClient()
  const key = ['invites', slug]
  const q = useQuery({ queryKey: key, queryFn: () => api.invites(slug) })
  const [role, setRole] = useState<Role>('member')
  const [single, setSingle] = useState(false)
  const [link, setLink] = useState<string | null>(null)
  const [copied, setCopied] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const create = useMutation({
    mutationFn: () => api.createInvite(slug, { role, days: 7, max_uses: single ? 1 : 0 }),
    onSuccess: (r) => {
      setLink(`${window.location.origin}/join/${r.token}`)
      setCopied(false)
      setError(null)
      qc.invalidateQueries({ queryKey: key })
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : 'Something went wrong'),
  })
  const revoke = useMutation({
    mutationFn: (id: number) => api.deleteInvite(slug, id),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
  })

  return (
    <section style={{ marginBottom: '2.5rem' }}>
      <SectionHead title="Invite link" aside={<span className="muted small">lasts 7 days</span>} />
      <div className="invite-make">
        {viewerRole === 'owner' && (
          <SegmentedControl aria-label="Role for people who join" className="segmented" value={role} onValueChange={(v) => v && setRole(v as Role)}>
            <SegmentedControlIndicator />
            <SegmentedControlItem value="member">Member</SegmentedControlItem>
            <SegmentedControlItem value="admin">Admin</SegmentedControlItem>
          </SegmentedControl>
        )}
        <label className="check">
          <input type="checkbox" checked={single} onChange={(e) => setSingle(e.currentTarget.checked)} />
          <span>One person only</span>
        </label>
        <button type="button" className="btn btn-sm" disabled={create.isPending} onClick={() => create.mutate()}>
          Make link
        </button>
      </div>
      {link && (
        <div className="invite-link">
          <code>{link}</code>
          <button
            type="button"
            className="btn btn-sm"
            onClick={async () => {
              await navigator.clipboard.writeText(link)
              setCopied(true)
            }}
          >
            {copied ? 'Copied' : 'Copy'}
          </button>
        </div>
      )}
      {link && <p className="role-note">Send it to the people you want. It is shown only now; make another if you lose it.</p>}
      {error && (
        <p role="alert" className="field-error">
          {error}
        </p>
      )}
      {(q.data?.length ?? 0) > 0 && (
        <ul className="invite-list" aria-label="Active invite links">
          {q.data!.map((inv) => (
            <li key={inv.id}>
              <span>
                {inv.role === 'admin' ? 'Admin' : 'Member'} link by {inv.created_by || 'someone'}
                <span className="muted small">
                  {' '}
                  · {inv.max_uses ? `${inv.uses} of ${inv.max_uses} used` : `${inv.uses} joined`} · until {dateFmt.format(inv.expires_at * 1000)}
                </span>
              </span>
              <button type="button" className="btn btn-quiet btn-sm" disabled={revoke.isPending} onClick={() => revoke.mutate(inv.id)}>
                Revoke
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
