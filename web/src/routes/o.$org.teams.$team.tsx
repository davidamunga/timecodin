import { useState } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useForm } from '@tanstack/react-form'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { Masthead, SectionHead } from '../components/Masthead'
import { api, ApiError, type Team, type TeamMember } from '../lib/api'
import { teamsCollection } from '../lib/collections'
import { useOrg } from './o.$org'
import { RowsSkeleton } from '../components/Loading'

export const Route = createFileRoute('/o/$org/teams/$team')({ component: TeamPage })

function TeamPage() {
  const org = useOrg()
  const { team: teamSlug } = Route.useParams()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const key = ['team', org.slug, teamSlug]
  const q = useQuery({ queryKey: key, queryFn: () => api.team(org.slug, teamSlug) })
  const refresh = () => {
    qc.invalidateQueries({ queryKey: key })
    teamsCollection(org.slug).utils.refetch()
  }

  const crumbs = [
    { label: org.name, to: '/o/$org', params: { org: org.slug } },
    { label: 'Teams', to: '/o/$org/teams', params: { org: org.slug } },
    { label: q.data?.team.name ?? teamSlug },
  ]

  if (q.isError) {
    return (
      <div className="page">
        <Masthead crumbs={crumbs} title="No such team">
          It may have been renamed or deleted, or it is private.
        </Masthead>
      </div>
    )
  }
  if (!q.data) return <RowsSkeleton rows={5} label="Loading team" />

  const { team, members, can_manage } = q.data
  return (
    <div className="page">
      <Masthead
        crumbs={crumbs}
        title={
          <>
            {team.name} {team.visibility === 'private' && <span className="tag" style={{ verticalAlign: 'middle' }}>Private</span>}
          </>
        }
      >
        {team.description || (can_manage ? 'No description yet. Add one in the settings below.' : null)}
      </Masthead>

      <section>
        <SectionHead title="Members" aside={<span className="muted small num">{members.length}</span>} />
        {members.length === 0 && <p className="empty-note">No members yet.</p>}
        <ul>
          {members.map((m) => (
            <MemberRow key={m.username} slug={org.slug} team={team.slug} m={m} canManage={can_manage} onChange={refresh} />
          ))}
        </ul>
        {can_manage && <AddToTeam slug={org.slug} team={team.slug} present={members} onAdded={refresh} />}
      </section>

      {can_manage && (
        <section className="section">
          <SectionHead title="Settings" />
          <TeamSettings
            slug={org.slug}
            team={team}
            onSaved={(next) => {
              if (next !== team.slug) navigate({ to: '/o/$org/teams/$team', params: { org: org.slug, team: next }, replace: true })
              else refresh()
            }}
          />
          {org.role !== 'member' && (
            <div className="danger-zone">
              <h3>Disband this team</h3>
              <p className="small">Members stay in {org.name}; only the team goes.</p>
              <div>
                <button
                  type="button"
                  className="btn btn-danger"
                  onClick={async () => {
                    if (!confirm(`Disband ${team.name}?`)) return
                    const tx = teamsCollection(org.slug).delete(team.slug)
                    await tx.when('settled')
                    if (tx.state === 'failed') return alert(tx.error?.message ?? 'Could not disband the team')
                    navigate({ to: '/o/$org/teams', params: { org: org.slug } })
                  }}
                >
                  Disband team
                </button>
              </div>
            </div>
          )}
        </section>
      )}
    </div>
  )
}

function MemberRow({ slug, team, m, canManage, onChange }: { slug: string; team: string; m: TeamMember; canManage: boolean; onChange: () => void }) {
  const remove = useMutation({ mutationFn: () => api.removeTeamMember(slug, team, m.username), onSuccess: onChange })
  const promote = useMutation({
    mutationFn: () => api.addTeamMember(slug, team, m.username, m.role === 'lead' ? 'member' : 'lead'),
    onSuccess: onChange,
  })
  return (
    <li className="row">
      <span className="person">
        <span className="avatar" aria-hidden>
          {m.username.slice(0, 1)}
        </span>
        <span className="row-title">
          {m.username} {m.role === 'lead' && <span className="tag tag-accent">Lead</span>}
        </span>
      </span>
      {canManage && (
        <span className="row-actions">
          <button type="button" className="btn btn-quiet btn-sm" onClick={() => promote.mutate()} disabled={promote.isPending}>
            {m.role === 'lead' ? 'Make member' : 'Make lead'}
          </button>
          <button type="button" className="btn btn-sm" onClick={() => remove.mutate()} disabled={remove.isPending}>
            Remove
          </button>
        </span>
      )}
    </li>
  )
}

function AddToTeam({ slug, team, present, onAdded }: { slug: string; team: string; present: TeamMember[]; onAdded: () => void }) {
  const orgMembers = useQuery({ queryKey: ['members', slug], queryFn: () => api.members(slug) })
  const candidates = (orgMembers.data ?? []).filter((m) => !present.some((p) => p.username === m.username))
  const form = useForm({
    defaultValues: { username: '', role: 'member' as 'member' | 'lead' },
    onSubmit: async ({ value, formApi }) => {
      await api.addTeamMember(slug, team, value.username, value.role)
      formApi.reset()
      onAdded()
    },
  })
  if (candidates.length === 0) {
    return <p className="small muted" style={{ marginTop: '1rem' }}>Everyone in the organization is already on this team.</p>
  }
  return (
    <form
      className="inline-form"
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <form.Field name="username" validators={{ onSubmit: ({ value }) => (!value ? 'Pick someone' : undefined) }}>
        {(field) => (
          <label style={{ display: 'grid', gap: '0.4rem', flex: '1 1 14rem' }}>
            <span className="label">Add from the organization</span>
            <select className="select" value={field.state.value} onChange={(e) => field.handleChange(e.currentTarget.value)}>
              <option value="">Choose a member…</option>
              {candidates.map((c) => (
                <option key={c.username} value={c.username}>
                  {c.username}
                </option>
              ))}
            </select>
            {field.state.meta.errors[0] && <span className="field-error">{field.state.meta.errors[0]}</span>}
          </label>
        )}
      </form.Field>
      <form.Field name="role">
        {(field) => (
          <label style={{ display: 'grid', gap: '0.4rem' }}>
            <span className="label">As</span>
            <select className="select" value={field.state.value} onChange={(e) => field.handleChange(e.currentTarget.value as 'member' | 'lead')}>
              <option value="member">Member</option>
              <option value="lead">Lead</option>
            </select>
          </label>
        )}
      </form.Field>
      <form.Subscribe selector={(s) => s.isSubmitting}>
        {(busy) => (
          <button type="submit" className="btn btn-primary" disabled={busy}>
            Add to team
          </button>
        )}
      </form.Subscribe>
    </form>
  )
}

function TeamSettings({ slug, team, onSaved }: { slug: string; team: Team; onSaved: (slug: string) => void }) {
  const [serverError, setServerError] = useState<string | null>(null)
  const form = useForm({
    defaultValues: { name: team.name, description: team.description, private: team.visibility === 'private' },
    onSubmit: async ({ value }) => {
      setServerError(null)
      try {
        const r = await api.updateTeam(slug, team.slug, {
          name: value.name.trim(),
          description: value.description.trim(),
          visibility: value.private ? 'private' : 'org',
        })
        onSaved(r.team.slug)
      } catch (err) {
        return setServerError(err instanceof ApiError ? err.message : 'Could not save')
      }
    },
  })
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <div className="setting">
        <div>
          <h3>Name and purpose</h3>
          <p>Renaming changes the team’s address.</p>
        </div>
        <div className="setting-control">
          <form.Field name="name" validators={{ onChange: ({ value }) => (!value.trim() ? 'A team needs a name' : undefined) }}>
            {(field) => (
              <Field invalid={field.state.meta.errors.length > 0 || undefined}>
                <FieldLabel>Name</FieldLabel>
                <Input value={field.state.value} onChange={(e) => field.handleChange(e.currentTarget.value)} />
                {field.state.meta.errors[0] && <span className="field-error">{field.state.meta.errors[0]}</span>}
              </Field>
            )}
          </form.Field>
          <form.Field name="description">
            {(field) => (
              <Field>
                <FieldLabel>Description</FieldLabel>
                <Input value={field.state.value} onChange={(e) => field.handleChange(e.currentTarget.value)} />
              </Field>
            )}
          </form.Field>
        </div>
      </div>
      <div className="setting">
        <div>
          <h3>Private team</h3>
          <p>Hidden from everyone except its members and the organization’s admins.</p>
        </div>
        <div className="setting-control">
          <form.Field name="private">
            {(field) => (
              <label className="switch-line">
                <Switch checked={field.state.value} onCheckedChange={(v) => field.handleChange(v)}>
                  <SwitchThumb />
                </Switch>
                {field.state.value ? 'Private' : 'Visible to the organization'}
              </label>
            )}
          </form.Field>
        </div>
      </div>
      <form.Subscribe selector={(s) => [s.isDirty, s.isSubmitting, serverError] as const}>
        {([dirty, busy, err]) => (
          <div style={{ display: 'flex', gap: '1rem', alignItems: 'center', marginTop: '1.2rem' }}>
            <button type="submit" className="btn btn-primary" disabled={!dirty || busy}>
              {busy ? 'Saving…' : 'Save changes'}
            </button>
            {err && (
              <span role="alert" className="field-error">
                {String(err)}
              </span>
            )}
          </div>
        )}
      </form.Subscribe>
    </form>
  )
}
