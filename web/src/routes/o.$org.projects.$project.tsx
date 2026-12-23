import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { RowsSkeleton } from '../components/loading'
import { Masthead } from '../components/masthead'
import { LoadError } from '../components/ui/feedback'
import { PeriodControls } from '../components/ui/period-controls'
import { Breakdown } from '../features/project/breakdown'
import { useOrg } from '../hooks/use-org'
import { periodSearch, usePeriod } from '../hooks/use-period'
import { label } from '../lib/format'
import { projectQuery, spendQuery } from '../lib/queries'

export const Route = createFileRoute('/o/$org/projects/$project')({ validateSearch: periodSearch, component: Project })

function Project() {
  const org = useOrg()
  const { project } = Route.useParams()
  const p = usePeriod('30')
  const q = useQuery(projectQuery(org.slug, project, p.period))
  const { data: spend } = useQuery(spendQuery(org.slug, p.period))

  return (
    <div className="page">
      <Masthead
        crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Projects' }]}
        title={project}
      >
        {label.range(p.period.start, p.period.end)}
      </Masthead>
      <div className="page-controls">
        <PeriodControls period={p} />
      </div>
      {q.isError ? (
        <LoadError what="this project" error={q.error} onRetry={q.refetch} />
      ) : !q.data ? (
        <RowsSkeleton rows={6} label="Loading this project" />
      ) : q.data.cumulative_total.seconds === 0 ? (
        <p className="empty-note">No time on {project} in this period. Try a longer range.</p>
      ) : (
        <Breakdown p={q.data} personal={org.personal} cost={spend?.projects[project]} />
      )}
    </div>
  )
}
