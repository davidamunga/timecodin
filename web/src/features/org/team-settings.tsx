import { useForm } from '@tanstack/react-form'
import { useNavigate } from '@tanstack/react-router'
import { Button } from '@/components/base/buttons/button'
import { FormError } from '../../components/ui/feedback'
import { TextField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import { SwitchField } from '../../components/ui/switch-field'
import { useAction } from '../../hooks/use-action'
import { useOptimistic } from '../../hooks/use-optimistic'
import { api, type OrgListItem, type Team } from '../../lib/api'
import { ask } from '../../lib/ask'
import { teamsCollection } from '../../lib/collections'
import { teamQuery } from '../../lib/queries'

export function TeamSettings({ org, team }: { org: string; team: Team }) {
  const navigate = useNavigate()
  const save = useAction((v: Partial<Team>) => api.updateTeam(org, team.slug, v), {
    onSuccess: async (r) => {
      void teamsCollection(org).utils.refetch()
      if (r.team.slug !== team.slug)
        await navigate({ to: '/o/$org/teams/$team', params: { org, team: r.team.slug }, replace: true })
    },
    refresh: [teamQuery(org, team.slug).queryKey],
  })
  const form = useForm({
    defaultValues: { name: team.name, description: team.description, private: team.visibility === 'private' },
    onSubmit: ({ value }) =>
      save.attempt({
        name: value.name.trim(),
        description: value.description.trim(),
        visibility: value.private ? 'private' : 'org',
      }),
  })
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <Setting title="Name and purpose" about="Renaming keeps the team’s address the same.">
        <form.Field
          name="name"
          validators={{ onChange: ({ value }) => (!value.trim() ? 'A team needs a name' : undefined) }}
        >
          {(field) => (
            <TextField
              label="Name"
              value={field.state.value}
              onChange={field.handleChange}
              error={field.state.meta.errors[0]}
            />
          )}
        </form.Field>
        <form.Field name="description">
          {(field) => <TextField label="Description" value={field.state.value} onChange={field.handleChange} />}
        </form.Field>
      </Setting>
      <Setting title="Private team" about="Hidden from everyone except its members and the organization’s admins.">
        <form.Field name="private">
          {(field) => (
            <SwitchField label="Private team" checked={field.state.value} onChange={field.handleChange}>
              {field.state.value ? 'Private' : 'Visible to the organization'}
            </SwitchField>
          )}
        </form.Field>
      </Setting>
      <div className="actions mt-5!">
        <form.Subscribe selector={(s) => s.isDirty && s.canSubmit}>
          {(ready) => (
            <Button type="submit" disabled={!ready || save.busy}>
              {save.busy ? 'Saving…' : 'Save changes'}
            </Button>
          )}
        </form.Subscribe>
        <FormError>{save.error}</FormError>
      </div>
    </form>
  )
}

export function DisbandTeam({ org, team }: { org: OrgListItem; team: Team }) {
  const navigate = useNavigate()
  const { track, error } = useOptimistic()
  const disband = async () => {
    const sure = await ask({
      title: `Disband ${team.name}?`,
      about: `Its members stay in ${org.name}.`,
      yes: 'Disband team',
      danger: true,
    })
    if (!sure) return
    if (await track(teamsCollection(org.slug).delete(team.slug)))
      navigate({ to: '/o/$org/teams', params: { org: org.slug } })
  }
  return (
    <div className="danger-zone">
      <h3>Disband this team</h3>
      <p className="small">Members stay in {org.name}; only the team goes.</p>
      <div className="actions">
        <Button variant="danger" onClick={disband}>
          Disband team
        </Button>
        <FormError>{error}</FormError>
      </div>
    </div>
  )
}
