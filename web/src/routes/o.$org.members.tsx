import { useMemo, useRef, useState } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useForm } from '@tanstack/react-form'
import { useDebouncedValue } from '@tanstack/react-pacer'
import { useVirtualizer } from '@tanstack/react-virtual'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Masthead } from '../components/Masthead'
import { api, ApiError, type Member, type Role } from '../lib/api'
import { meQuery } from '../lib/session'
import { InviteLinks } from '../components/InviteLinks'
import { useOrg } from './o.$org'

export const Route = createFileRoute('/o/$org/members')({ component: Members })

const ROLE_NOTE: Record<Role, string> = {
  owner: 'Everything, including deleting the organization.',
  admin: 'Manages members, teams, folders and settings.',
  member: 'Sees the dashboard, joins teams.',
}

const ROW = 64

function Members() {
  const org = useOrg()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const me = useQuery(meQuery).data
  const key = ['members', org.slug]
  const q = useQuery({ queryKey: key, queryFn: () => api.members(org.slug) })
  const isAdmin = org.role !== 'member'
  const [search, setSearch] = useState('')
  const [term] = useDebouncedValue(search, { wait: 150 })
  const [error, setError] = useState<string | null>(null)

  const list = useMemo(() => {
    const t = term.trim().toLowerCase()
    return (q.data ?? []).filter((m) => !t || m.username.includes(t))
  }, [q.data, term])

  const done = () => {
    setError(null)
    qc.invalidateQueries({ queryKey: key })
    qc.invalidateQueries({ queryKey: ['orgs'] })
  }
  const fail = (err: unknown) => setError(err instanceof ApiError ? err.message : 'Something went wrong')

  const setRole = useMutation({
    mutationFn: ({ username, role }: { username: string; role: Role }) => api.setMemberRole(org.slug, username, role),
    onSuccess: done,
    onError: fail,
  })
  const remove = useMutation({
    mutationFn: (username: string) => api.removeMember(org.slug, username),
    onSuccess: (_, username) => {
      if (username === me?.username) {
        qc.invalidateQueries({ queryKey: ['orgs'] })
        navigate({ to: '/' })
      } else done()
    },
    onError: fail,
  })

  const scroller = useRef<HTMLDivElement>(null)
  const v = useVirtualizer({ count: list.length, getScrollElement: () => scroller.current, estimateSize: () => ROW, overscan: 8 })

  return (
    <div className="page">
      <Masthead
        crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Members' }]}
        title={
          <>
            Members <span className="muted num">{q.data?.length ?? ''}</span>
          </>
        }
      >
        People in {org.name}. Roles decide who can change settings; everyone’s own data stays theirs.
      </Masthead>

      {isAdmin && <InviteLinks slug={org.slug} viewerRole={org.role} />}
      {isAdmin && <AskMember slug={org.slug} isOwner={org.role === 'owner'} />}

      <dl className="marginalia" style={{ marginTop: 0, marginBottom: '2rem' }}>
        {(Object.keys(ROLE_NOTE) as Role[]).map((r) => (
          <div key={r}>
            <dt className="eyebrow">{r}</dt>
            <dd className="small" style={{ font: 'inherit', fontSize: 'var(--step--1)', color: 'var(--ink-2)' }}>
              {ROLE_NOTE[r]}
            </dd>
          </div>
        ))}
      </dl>

      {error && (
        <p role="alert" className="field-error" style={{ marginBottom: '1rem' }}>
          {error}
        </p>
      )}

      <h2 className="pane-title">
        <span>Roster</span>
        <span className="num">{list.length}</span>
      </h2>
      {(q.data?.length ?? 0) > 8 && (
        <Input type="search" aria-label="Filter members" placeholder="Find someone…" value={search} onChange={(e) => setSearch(e.currentTarget.value)} />
      )}
      <div ref={scroller} className="ledger-scroll" style={{ maxHeight: '36rem' }}>
        <ul style={{ height: v.getTotalSize(), position: 'relative' }}>
          {v.getVirtualItems().map((row) => {
            const m = list[row.index]
            return (
              <li key={m.username} style={{ position: 'absolute', inset: '0 0 auto 0', height: ROW, transform: `translateY(${row.start}px)` }}>
                <MemberLine
                  m={m}
                  self={m.username === me?.username}
                  viewerRole={org.role}
                  busy={setRole.isPending || remove.isPending}
                  onRole={(role) => setRole.mutate({ username: m.username, role })}
                  onRemove={() => {
                    const self = m.username === me?.username
                    if (confirm(self ? `Leave ${org.name}?` : `Remove ${m.username} from ${org.name}?`)) remove.mutate(m.username)
                  }}
                />
              </li>
            )
          })}
        </ul>
      </div>
    </div>
  )
}

function MemberLine({
  m,
  self,
  viewerRole,
  busy,
  onRole,
  onRemove,
}: {
  m: Member
  self: boolean
  viewerRole: Role
  busy: boolean
  onRole: (r: Role) => void
  onRemove: () => void
}) {
  const canEdit = viewerRole !== 'member' && !(m.role === 'owner' && viewerRole !== 'owner')
  const joined = new Date(m.joined_at * 1000).toLocaleDateString(undefined, { month: 'short', year: 'numeric' })
  return (
    <div className="row" style={{ height: '100%' }}>
      <span className="person">
        <span className="avatar" aria-hidden>
          {m.username.slice(0, 1)}
        </span>
        <span>
          <span className="row-title">
            {m.username}
            {self && <span className="muted small">(you)</span>}
          </span>
          <span className="row-sub">Joined {joined}</span>
        </span>
      </span>
      <span className="row-actions">
        {canEdit ? (
          <select
            className="select compact"
            aria-label={`Role for ${m.username}`}
            value={m.role}
            disabled={busy}
            onChange={(e) => onRole(e.currentTarget.value as Role)}
          >
            <option value="member">Member</option>
            {(viewerRole === 'owner' || m.role === 'admin') && <option value="admin">Admin</option>}
            {viewerRole === 'owner' && <option value="owner">Owner</option>}
          </select>
        ) : (
          <span className={m.role === 'owner' ? 'tag tag-accent' : 'tag'}>{m.role}</span>
        )}
        {(self || canEdit) && (
          <button type="button" className="btn btn-quiet btn-sm" onClick={onRemove} disabled={busy}>
            {self ? 'Leave' : 'Remove'}
          </button>
        )}
      </span>
    </div>
  )
}

/** Invite someone by username. They join when they say yes. */
function AskMember({ slug, isOwner }: { slug: string; isOwner: boolean }) {
  const qc = useQueryClient()
  const key = ['org-requests', slug]
  const pending = useQuery({ queryKey: key, queryFn: () => api.orgRequests(slug) })
  const withdraw = useMutation({
    mutationFn: (username: string) => api.withdrawRequest(slug, username),
    onSettled: () => {
      qc.invalidateQueries({ queryKey: key })
      qc.invalidateQueries({ queryKey: ['members', slug] })
    },
  })
  const [serverError, setServerError] = useState<string | null>(null)
  const form = useForm({
    defaultValues: { username: '', role: 'member' as Role },
    onSubmit: async ({ value, formApi }) => {
      setServerError(null)
      try {
        await api.askMember(slug, value.username.trim().toLowerCase(), value.role)
        formApi.reset()
        qc.invalidateQueries({ queryKey: key })
      } catch (err) {
        return setServerError(err instanceof ApiError && err.status === 404 ? 'No TimeCodin user by that name.' : (err as Error).message)
      }
    },
  })
  return (
    <section style={{ marginBottom: '1.5rem' }}>
      <form
        className="inline-form"
        onSubmit={(e) => {
          e.preventDefault()
          form.handleSubmit()
        }}
      >
        <form.Field name="username" validators={{ onSubmit: ({ value }) => (!value.trim() ? 'Who should join?' : undefined) }}>
          {(field) => (
            <Field invalid={field.state.meta.errors.length > 0 || undefined}>
              <FieldLabel>Invite by username</FieldLabel>
              <Input
                placeholder="ada"
                autoComplete="off"
                spellCheck={false}
                value={field.state.value}
                onChange={(e) => field.handleChange(e.currentTarget.value)}
              />
              {field.state.meta.errors[0] && <span className="field-error">{field.state.meta.errors[0]}</span>}
            </Field>
          )}
        </form.Field>
        <form.Field name="role">
          {(field) => (
            <label style={{ display: 'grid', gap: '0.4rem' }}>
              <span className="label">Role</span>
              <select className="select" value={field.state.value} onChange={(e) => field.handleChange(e.currentTarget.value as Role)}>
                <option value="member">Member</option>
                {isOwner && <option value="admin">Admin</option>}
                {isOwner && <option value="owner">Owner</option>}
              </select>
            </label>
          )}
        </form.Field>
        <form.Subscribe selector={(s) => [s.isSubmitting, serverError] as const}>
          {([busy, err]) => (
            <>
              <button type="submit" className="btn btn-primary" disabled={busy}>
                Invite
              </button>
              {err && (
                <span role="alert" className="field-error" style={{ flexBasis: '100%' }}>
                  {String(err)}
                </span>
              )}
            </>
          )}
        </form.Subscribe>
      </form>
      <p className="role-note">They see the invitation next time they open TimeCodin, and join when they accept.</p>
      {(pending.data?.length ?? 0) > 0 && (
        <ul className="invite-list" aria-label="Waiting for an answer">
          {pending.data!.map((r) => (
            <li key={r.username}>
              <span>
                {r.username}
                <span className="muted small"> · {r.role} · invited by {r.invited_by || 'someone'} · waiting for an answer</span>
              </span>
              <button type="button" className="btn btn-quiet btn-sm" disabled={withdraw.isPending} onClick={() => withdraw.mutate(r.username)}>
                Take back
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
