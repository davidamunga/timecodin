import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { ProgressSkeleton } from '../components/loading'
import { LoadError } from '../components/ui/feedback'
import { ActivityGrid } from '../features/progress/activity-grid'
import { Gauges } from '../features/progress/gauges'
import { Milestones } from '../features/progress/milestones'
import { Patterns } from '../features/progress/patterns'
import { Achievements, YourLevel } from '../features/progress/your-level'
import { useOrg } from '../hooks/use-org'
import { insightsQuery, orgsQuery } from '../lib/queries'

export const Route = createFileRoute('/o/$org/progress')({ component: ProgressPage })

/** How you are doing over the long run. These are always the viewer's own
 * numbers, whichever organization is open, and no period changes them. */
function ProgressPage() {
  const org = useOrg()
  const { data: orgs } = useSuspenseQuery(orgsQuery)
  const q = useQuery(insightsQuery)
  // Your own workspace holds only your time, where an organization's year is everyone's.
  const mine = orgs.find((o) => o.personal) ?? org
  const n = q.data

  return (
    <div className="page">
      {q.isError && !n ? (
        <LoadError what="your progress" error={q.error} onRetry={q.refetch} />
      ) : !n ? (
        <ProgressSkeleton />
      ) : (
        <>
          <YourLevel level={n.level} />
          <Gauges insights={n} />
          <ActivityGrid slug={mine.slug} />
          <Patterns insights={n} />
          <Milestones milestones={n.milestones} />
          <Achievements items={n.achievements} />
        </>
      )}
    </div>
  )
}
