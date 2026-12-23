import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useMemo } from 'react'
import { Ledger } from '../../components/ledger'
import { SectionHead } from '../../components/masthead'
import type { Insights, OrgListItem, Summaries } from '../../lib/api'
import { merge, topItems } from '../../lib/format'
import { rangeEndingToday } from '../../lib/period'
import { insightsQuery, meQuery, spendQuery, summariesQuery } from '../../lib/queries'
import { ActivityGrid } from './activity-grid'
import { LineSplit } from './line-split'
import { Milestones } from './milestones'
import { Now } from './now'
import { CalmDays, RhythmClock } from './patterns'
import { ProjectsTable } from './projects-table'
import { Standings } from './standings'
import { Facts, Hero } from './summary'
import { TimeViews } from './time-views'
import { YourLevel } from './your-level'

/** Everything the overview says about a period that has time in it. */
export function Report({
  s,
  prev,
  prevLabel,
  org,
}: {
  s: Summaries
  prev?: Summaries
  prevLabel: string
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
      <Hero s={s} projects={projects} languages={languages} prev={prev} prevLabel={prevLabel} />
      <TimeViews s={s} long={long} insights={insights} spend={spend} />
      <Facts s={s} spend={spend} projects={projects} languages={languages} />
      <Now team={!org.personal} />
      <section className="section" aria-label="Projects">
        <SectionHead title="Projects" aside={<span className="muted small num">{projects.length}</span>} />
        <ProjectsTable s={s} slug={org.slug} lines={s.lines} spend={spend} />
      </section>
      {!org.personal && <Standings members={s.members} scope={s.scope} me={me.username} />}
      <Tools s={s} />
      {insights && <Patterns insights={insights} title={org.personal ? 'Patterns' : 'Your patterns'} />}
      {s.lines && s.lines.ai + s.lines.human > 0 && <LineSplit lines={s.lines} trend={long?.lines} />}
      <ActivityGrid slug={org.slug} />
      <YourLevel />
      <Milestones />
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

function Patterns({ insights, title }: { insights: Insights; title: string }) {
  const rhythm = insights.rhythm.hours.some((x) => x > 0)
  const week = insights.week.some((d) => d.seconds > 0)
  if (!rhythm && !week) return null
  return (
    <section className="section" aria-label="Patterns">
      <SectionHead title={title} aside={<span className="muted small">Last {insights.rhythm.days} days</span>} />
      <div className="ov-patterns">
        {rhythm && <RhythmClock rhythm={insights.rhythm} />}
        {week && <CalmDays week={insights.week} calm={insights.calm} />}
      </div>
    </section>
  )
}
