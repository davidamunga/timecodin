import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useMemo } from 'react'
import { Ledger } from '../../components/ledger'
import { SectionHead } from '../../components/masthead'
import type { OrgListItem, Summaries } from '../../lib/api'
import { merge, topItems } from '../../lib/format'
import { rangeEndingToday } from '../../lib/period'
import { insightsQuery, meQuery, spendQuery, summariesQuery } from '../../lib/queries'
import { LineSplit } from './line-split'
import { ProjectsTable } from './projects-table'
import { Standings } from './standings'
import { Hero } from './summary'
import { TimeViews } from './time-views'

/** Everything the overview says about a period that has time in it. */
export function Report({
  s,
  prev,
  prevLabel,
  prevLoading,
  org,
}: {
  s: Summaries
  prev?: Summaries
  prevLabel: string
  prevLoading: boolean
  org: OrgListItem
}) {
  const { data: me } = useSuspenseQuery(meQuery)
  const { data: insights } = useQuery(insightsQuery)
  // 90 days for the stream and trends; the same query the 90-day view uses.
  const { data: long } = useQuery(summariesQuery(org.slug, rangeEndingToday(90)))
  const { data: spend } = useQuery(spendQuery(org.slug, { start: s.start, end: s.end }))
  const projects = useMemo(() => merge(s.data, (d) => d.projects), [s])
  const languages = useMemo(() => merge(s.data, (d) => d.languages), [s])

  return (
    <>
      <Hero
        s={s}
        projects={projects}
        languages={languages}
        prev={prev}
        prevLabel={prevLabel}
        prevLoading={prevLoading}
        spend={spend}
      />
      <TimeViews s={s} long={long} insights={insights} spend={spend} />
      <section className="section" aria-label="Projects">
        <SectionHead title="Projects" aside={<span className="muted small num">{projects.length}</span>} />
        <ProjectsTable s={s} slug={org.slug} lines={s.lines} spend={spend} />
      </section>
      {!org.personal && <Standings members={s.members} scope={s.scope} me={me.username} />}
      <Tools s={s} />
      {s.lines && s.lines.ai + s.lines.human > 0 && <LineSplit lines={s.lines} trend={long?.lines} />}
    </>
  )
}

function Tools({ s }: { s: Summaries }) {
  const languages = useMemo(() => merge(s.data, (d) => d.languages), [s])
  const editors = useMemo(() => merge(s.data, (d) => d.editors), [s])
  const machines = useMemo(() => merge(s.data, (d) => d.machines), [s])
  return (
    <section className="section split two" aria-label="Languages and editors">
      <div>
        <SectionHead title="Languages" />
        <Ledger items={topItems(languages)} noun="language" logo="language" />
      </div>
      <div>
        <SectionHead title="Editors" />
        <Ledger items={topItems(editors)} noun="editor" logo="editor" />
        {machines.length > 1 && (
          <div className="ov-sub">
            <SectionHead title="Machines" />
            <Ledger items={topItems(machines)} noun="machine" logo="system" />
          </div>
        )}
      </div>
    </section>
  )
}
