import { useLiveQuery } from '@tanstack/react-db'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { Chip } from '@/components/base/badges/chip'
import { RowsSkeleton } from '../components/loading'
import { Masthead } from '../components/masthead'
import { LoadError } from '../components/ui/feedback'
import { NewTeam } from '../features/org/new-team'
import { useOrg } from '../hooks/use-org'
import type { Team } from '../lib/api'
import { teamsCollection } from '../lib/collections'
import { plural } from '../lib/format'
import { teamsQuery } from '../lib/queries'

export const Route = createFileRoute('/o/$org/teams/')({ component: Teams })

function Teams() {
  const org = useOrg()
  const teams = teamsCollection(org.slug)
  // The collection fetches; this only watches the same query for a failure.
  const { error: failed } = useQuery({ ...teamsQuery(org.slug), enabled: false })
  const { data = [], isLoading } = useLiveQuery({
    query: (q) => q.from({ t: teams }).orderBy(({ t }) => t.name, 'asc'),
  })
  const isAdmin = org.role !== 'member'

  return (
    <div className="page">
      <Masthead
        crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Teams' }]}
        title="Teams"
      >
        Smaller groups inside {org.name}. Private teams are visible only to their members and admins.
      </Masthead>

      {isAdmin && <NewTeam key={org.slug} slug={org.slug} />}

      <h2 className="pane-title">
        <span>{isAdmin ? 'All teams' : 'Teams you can see'}</span>
        <span>{data.length}</span>
      </h2>
      {failed && data.length === 0 ? (
        <LoadError what="the teams" error={failed} onRetry={() => teams.utils.refetch()} />
      ) : isLoading ? (
        <RowsSkeleton rows={4} label="Loading teams" />
      ) : data.length === 0 ? (
        <p className="empty-note">No teams yet. {isAdmin ? 'Create one above.' : 'Admins can create teams.'}</p>
      ) : (
        <ul className="rise-in">
          {data.map((t) => (
            <li key={t.slug}>
              <TeamLink org={org.slug} team={t} />
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function TeamLink({ org, team: t }: { org: string; team: Team }) {
  return (
    <Link to="/o/$org/teams/$team" params={{ org, team: t.slug }} className="row pick">
      <span>
        <span className="row-title">
          <span className="team-name">{t.name}</span>
          {t.visibility === 'private' && (
            <Chip variant="caption" color="neutral">
              Private
            </Chip>
          )}
        </span>
        {t.description && <span className="row-sub">{t.description}</span>}
      </span>
      <span className="muted small num">{plural(t.member_count, 'member')} →</span>
    </Link>
  )
}
