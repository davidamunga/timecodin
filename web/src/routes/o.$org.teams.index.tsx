import { createFileRoute, Link } from '@tanstack/react-router'
import { useLiveQuery } from '@tanstack/react-db'
import { useForm } from '@tanstack/react-form'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Masthead } from '../components/Masthead'
import { teamsCollection } from '../lib/collections'
import { useOrg } from './o.$org'
import { RowsSkeleton } from '../components/Loading'

export const Route = createFileRoute('/o/$org/teams/')({ component: Teams })

function Teams() {
  const org = useOrg()
  const teams = teamsCollection(org.slug)
  const { data = [], isLoading } = useLiveQuery({
    query: (q) => q.from({ t: teams }).orderBy(({ t }) => t.name, 'asc'),
  })
  const isAdmin = org.role !== 'member'

  return (
    <div className="page">
      <Masthead crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Teams' }]} title="Teams">
        Smaller groups inside {org.name}. Private teams are visible only to their members and admins.
      </Masthead>

      {isAdmin && <NewTeam slug={org.slug} />}

      <h2 className="pane-title">
        <span>{isAdmin ? 'All teams' : 'Teams you can see'}</span>
        <span>{data.length}</span>
      </h2>
      {isLoading ? (
        <RowsSkeleton rows={4} label="Loading teams" />
      ) : data.length === 0 ? (
        <p className="empty-note">No teams yet. {isAdmin ? 'Create one above.' : 'Admins can create teams.'}</p>
      ) : (
        <ul>
          {data.map((t, i) => (
            <li key={t.slug} style={{ animation: `rise .5s var(--ease) ${i * 40}ms both` }}>
              <Link to="/o/$org/teams/$team" params={{ org: org.slug, team: t.slug }} className="row pick" style={{ textDecoration: 'none' }}>
                <span>
                  <span className="row-title">
                    <span className="display" style={{ fontSize: 'var(--step-1)' }}>
                      {t.name}
                    </span>
                    {t.visibility === 'private' && <span className="tag">Private</span>}
                  </span>
                  {t.description && <span className="row-sub">{t.description}</span>}
                </span>
                <span className="muted small num">
                  {t.member_count} {t.member_count === 1 ? 'member' : 'members'} →
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function NewTeam({ slug }: { slug: string }) {
  const teams = teamsCollection(slug)
  const form = useForm({
    defaultValues: { name: '', description: '' },
    onSubmit: ({ value, formApi }) => {
      teams.insert({
        id: -Date.now(),
        slug: `pending-${Date.now()}`, // the server picks the real slug
        name: value.name.trim(),
        description: value.description.trim(),
        visibility: 'org',
        member_count: 0,
        created_at: Math.floor(Date.now() / 1000),
      })
      formApi.reset()
    },
  })
  return (
    <form
      className="inline-form"
      style={{ marginBottom: '1.5rem' }}
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <form.Field name="name" validators={{ onSubmit: ({ value }) => (!value.trim() ? 'Name the team' : undefined) }}>
        {(field) => (
          <Field invalid={field.state.meta.errors.length > 0 || undefined}>
            <FieldLabel>New team</FieldLabel>
            <Input placeholder="Platform" value={field.state.value} onChange={(e) => field.handleChange(e.currentTarget.value)} onBlur={field.handleBlur} />
            {field.state.meta.errors[0] && <span className="field-error">{field.state.meta.errors[0]}</span>}
          </Field>
        )}
      </form.Field>
      <form.Field name="description">
        {(field) => (
          <Field>
            <FieldLabel>What it does</FieldLabel>
            <Input placeholder="Keeps the lights on" value={field.state.value} onChange={(e) => field.handleChange(e.currentTarget.value)} />
          </Field>
        )}
      </form.Field>
      <button type="submit" className="btn btn-primary">
        Create team
      </button>
    </form>
  )
}
