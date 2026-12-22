import { useForm } from '@tanstack/react-form'
import { useQuery } from '@tanstack/react-query'
import { Avatar } from '@/components/base/avatar/avatar'
import { Chip } from '@/components/base/badges/chip'
import { Button } from '@/components/base/buttons/button'
import { SectionHead } from '../../components/masthead'
import { FormError, LoadError } from '../../components/ui/feedback'
import { SelectField } from '../../components/ui/fields'
import { useAction } from '../../hooks/use-action'
import { api, type TeamMember } from '../../lib/api'
import { teamsCollection } from '../../lib/collections'
import { initial } from '../../lib/format'
import { membersQuery, teamQuery } from '../../lib/queries'

type TeamRole = 'member' | 'lead'
type Where = { org: string; team: string }

/** After any change: this team, and the list that counts its members. */
const after = ({ org, team }: Where) => ({
  onSuccess: () => void teamsCollection(org).utils.refetch(),
  refresh: [teamQuery(org, team).queryKey],
})

export function TeamMembers({ org, team, members, canManage }: Where & { members: TeamMember[]; canManage: boolean }) {
  return (
    <section>
      <SectionHead title="Members" aside={<span className="muted small num">{members.length}</span>} />
      {members.length === 0 && <p className="empty-note">No members yet.</p>}
      <ul>
        {members.map((m) => (
          <MemberRow key={m.username} org={org} team={team} m={m} canManage={canManage} />
        ))}
      </ul>
      {canManage && <AddToTeam org={org} team={team} present={members} />}
    </section>
  )
}

function MemberRow({ org, team, m, canManage }: Where & { m: TeamMember; canManage: boolean }) {
  const lead = m.role === 'lead'
  const remove = useAction(() => api.removeTeamMember(org, team, m.username), after({ org, team }))
  const promote = useAction(
    () => api.addTeamMember(org, team, m.username, lead ? 'member' : 'lead'),
    after({ org, team }),
  )
  const busy = remove.busy || promote.busy
  return (
    <li className="row">
      <span className="person">
        <Avatar initials={initial(m.username).toUpperCase()} aria-hidden />
        <span className="row-title">
          {m.username}{' '}
          {lead && (
            <Chip variant="caption" color="blue">
              Lead
            </Chip>
          )}
        </span>
      </span>
      {canManage && (
        <span className="row-actions">
          <FormError>{remove.error ?? promote.error}</FormError>
          <Button
            variant="ghost"
            size="small"
            aria-label={`Make ${m.username} a ${lead ? 'member' : 'lead'}`}
            onClick={() => promote.run()}
            disabled={busy}
          >
            {lead ? 'Make member' : 'Make lead'}
          </Button>
          <Button
            variant="secondary"
            size="small"
            aria-label={`Remove ${m.username}`}
            onClick={() => remove.run()}
            disabled={busy}
          >
            Remove
          </Button>
        </span>
      )}
    </li>
  )
}

function AddToTeam({ org, team, present }: Where & { present: TeamMember[] }) {
  const q = useQuery(membersQuery(org))
  const candidates = (q.data ?? []).filter((m) => !present.some((p) => p.username === m.username))
  const add = useAction(
    (v: { username: string; role: TeamRole }) => api.addTeamMember(org, team, v.username, v.role),
    after({ org, team }),
  )
  const form = useForm({
    defaultValues: { username: '', role: 'member' as TeamRole },
    onSubmit: async ({ value, formApi }) => {
      if (await add.attempt(value)) formApi.reset()
    },
  })
  if (q.isPending) return null
  if (q.isError) return <LoadError what="who could join" error={q.error} onRetry={q.refetch} />
  if (candidates.length === 0)
    return <p className="small muted mt-4!">Everyone in the organization is already on this team.</p>
  return (
    <form
      className="inline-form mt-4!"
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <form.Field name="username" validators={{ onSubmit: ({ value }) => (!value ? 'Pick someone' : undefined) }}>
        {(field) => (
          <SelectField
            label="Add from the organization"
            value={field.state.value}
            onChange={field.handleChange}
            error={field.state.meta.errors[0]}
            options={[
              { value: '', label: 'Choose a member…' },
              ...candidates.map((c) => ({ value: c.username, label: c.username })),
            ]}
          />
        )}
      </form.Field>
      <form.Field name="role">
        {(field) => (
          <SelectField
            label="As"
            value={field.state.value}
            onChange={field.handleChange}
            options={[
              { value: 'member', label: 'Member' },
              { value: 'lead', label: 'Lead' },
            ]}
          />
        )}
      </form.Field>
      <Button type="submit" disabled={add.busy}>
        Add to team
      </Button>
      <FormError>{add.error}</FormError>
    </form>
  )
}
