import { useQuery } from '@tanstack/react-query'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { RowsSkeleton } from '../components/loading'
import { Masthead } from '../components/masthead'
import { LoadError } from '../components/ui/feedback'
import { PeriodControls } from '../components/ui/period-controls'
import { Segmented } from '../components/ui/segmented'
import { ConnectAgent } from '../features/agents/connect-agent'
import { AgentReportView } from '../features/agents/report'
import { LiveTurns } from '../features/agents/turns'
import { useOrg } from '../hooks/use-org'
import { type PeriodSearch, periodSearch, usePeriod } from '../hooks/use-period'
import { label } from '../lib/format'
import { agentsQuery } from '../lib/queries'

export const Route = createFileRoute('/o/$org/agents')({
  validateSearch: (s: Record<string, unknown>): PeriodSearch & { whose?: 'me' } => ({
    ...periodSearch(s),
    whose: s.whose === 'me' ? 'me' : undefined,
  }),
  component: Agents,
})

function Agents() {
  const org = useOrg()
  const navigate = useNavigate({ from: Route.fullPath })
  const { whose = 'team' } = Route.useSearch()
  const team = !org.personal && whose === 'team'
  const p = usePeriod('7')
  const q = useQuery({
    ...agentsQuery(team ? org.slug : null, p.period),
    refetchInterval: p.isCurrent ? 60_000 : false,
  })
  const r = q.data
  const empty = !!r && r.totals.turns === 0 && r.totals.tokens === 0

  return (
    <div className="page">
      <Masthead
        crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Agents' }]}
        title="Agents"
      >
        {label.range(p.period.start, p.period.end)} ·{' '}
        {!team
          ? 'What your coding agents did, next to what you did. Only you see this.'
          : r?.scope === 'self'
            ? `${org.name} keeps member stats to admins, so this is only you.`
            : `Everyone’s coding agents in ${org.name}, next to their own time. Prompt by prompt detail stays with each person.`}
      </Masthead>

      <div className="page-controls">
        {!org.personal && (
          <Segmented
            label="Whose agents"
            value={whose}
            onChange={(v) =>
              navigate({
                search: (s) => ({ ...s, whose: v === 'me' ? 'me' : undefined }),
                replace: true,
                resetScroll: false,
              })
            }
            options={[
              { value: 'team', label: 'Team' },
              { value: 'me', label: 'Just me' },
            ]}
          />
        )}
        <PeriodControls period={p} />
      </div>

      {q.isError ? (
        <LoadError what="agent activity" error={q.error} onRetry={q.refetch} />
      ) : !r ? (
        <RowsSkeleton rows={6} label="Loading agent activity" />
      ) : (
        <>
          <LiveTurns turns={r.live} />
          {empty ? (
            <p className="empty-note">
              No agent activity in this period{p.isCurrent ? '. Connect an agent below, then send it a prompt.' : '.'}
            </p>
          ) : (
            <AgentReportView r={r} org={org.slug} team={team} />
          )}
          <ConnectAgent open={empty && p.isCurrent} />
        </>
      )}
    </div>
  )
}
