import type { ReactNode } from 'react'
import { SectionHead } from '../../components/masthead'
import type { AgentReport } from '../../lib/api'
import { DayLanes, HourStrip } from './charts'
import { AgentFacts, Overlap } from './overlap'
import { AgentsTable, ModelsTable, PeopleTable, ProjectTable } from './tables'
import { RecentTurns } from './turns'

export function AgentReportView({ r, org, team }: { r: AgentReport; org: string; team: boolean }) {
  return (
    <>
      <Overlap totals={r.totals} team={team} />
      <AgentFacts r={r} team={team} />
      <Part title="By day" note={`${team ? 'people' : 'you'} · agents`}>
        <DayLanes days={r.days} />
      </Part>
      <Part title="Hours the agents ran">
        <HourStrip hours={r.hours} />
      </Part>
      {team && !!r.members?.length && (
        <Part title="People" note="alphabetical, not a ranking">
          <PeopleTable members={r.members} />
        </Part>
      )}
      <Part title="Projects">
        <ProjectTable rows={r.projects} org={org} team={team} />
      </Part>
      {r.agents.length > 1 && (
        <Part title="Agents">
          <AgentsTable rows={r.agents} />
        </Part>
      )}
      {r.models.length > 0 && (
        <Part title="Models" note="tokens in · out · cache">
          <ModelsTable models={r.models} />
        </Part>
      )}
      {r.recent.length > 0 && (
        <Part title={team ? 'Your recent prompts' : 'Recent prompts'}>
          <RecentTurns turns={r.recent} nameAgent={r.agents.length > 1} longest={r.totals.longest_turn} />
        </Part>
      )}
    </>
  )
}

function Part({ title, note, children }: { title: string; note?: string; children: ReactNode }) {
  return (
    <section className="section">
      <SectionHead title={title} aside={note && <span className="muted small">{note}</span>} />
      {children}
    </section>
  )
}
