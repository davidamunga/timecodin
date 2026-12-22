import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Chip } from '@/components/base/badges/chip'
import { RowsSkeleton } from '../components/loading'
import { Masthead, SectionHead } from '../components/masthead'
import { LoadError } from '../components/ui/feedback'
import { TeamMembers } from '../features/org/team-members'
import { DisbandTeam, TeamSettings } from '../features/org/team-settings'
import { useOrg } from '../hooks/use-org'
import { ApiError } from '../lib/api'
import { teamQuery } from '../lib/queries'

export const Route = createFileRoute('/o/$org/teams/$team')({ component: TeamPage })

function TeamPage() {
  const org = useOrg()
  const { team: slug } = Route.useParams()
  const q = useQuery(teamQuery(org.slug, slug))
  const crumbs = [
    { label: org.name, to: '/o/$org', params: { org: org.slug } },
    { label: 'Teams', to: '/o/$org/teams', params: { org: org.slug } },
    { label: q.data?.team.name ?? slug },
  ]

  if (q.isPending) return <RowsSkeleton rows={5} label="Loading team" />
  if (!q.data)
    return (
      <div className="page">
        {q.error instanceof ApiError && q.error.status === 404 ? (
          <Masthead crumbs={crumbs} title="No such team">
            It may have been renamed or deleted, or it is private.
          </Masthead>
        ) : (
          <>
            <Masthead crumbs={crumbs} title={slug} />
            <LoadError what="this team" error={q.error} onRetry={q.refetch} />
          </>
        )}
      </div>
    )

  const { team, members, can_manage } = q.data
  return (
    <div className="page" key={team.slug}>
      <Masthead
        crumbs={crumbs}
        title={
          <>
            {team.name}{' '}
            {team.visibility === 'private' && (
              <Chip variant="caption" color="neutral" className="align-middle">
                Private
              </Chip>
            )}
          </>
        }
      >
        {team.description || (can_manage ? 'No description yet. Add one in the settings below.' : null)}
      </Masthead>
      <TeamMembers org={org.slug} team={team.slug} members={members} canManage={can_manage} />
      {can_manage && (
        <section className="section">
          <SectionHead title="Settings" />
          <TeamSettings org={org.slug} team={team} />
          {org.role !== 'member' && <DisbandTeam org={org} team={team} />}
        </section>
      )}
    </div>
  )
}
