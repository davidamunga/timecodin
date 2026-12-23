import { useMemo } from 'react'
import { AiSpend } from '../../components/ai-spend'
import { BracedTotal } from '../../components/braced-total'
import { DailyChart } from '../../components/daily-chart'
import { Ledger } from '../../components/ledger'
import { SectionHead } from '../../components/masthead'
import { Stat, Stats } from '../../components/ui/stats'
import type { Item, ProjectSummary } from '../../lib/api'
import { busiestDay, daysCoded, duration, label, merge } from '../../lib/format'
import { BranchCosts } from './branch-costs'
import { BranchLives } from './branch-lives'
import { ProjectGoal } from './project-goal'
import { Treemap } from './treemap'

/** One project over a period: when, on which branches and files, by whom. */
export function Breakdown({ p, personal, cost = 0 }: { p: ProjectSummary; personal: boolean; cost?: number }) {
  const languages = useMemo(() => merge(p.data, (d) => d.languages), [p])
  return (
    <>
      <section className="hero" aria-label="Summary">
        <BracedTotal seconds={p.cumulative_total.seconds} />
      </section>
      <ProjectGoal project={p.project} />
      <Facts p={p} personal={personal} languages={languages.length} cost={cost} />
      <section className="section" aria-label="Time by day">
        <DailyChart days={p.data} by="languages" />
      </section>
      {!!p.branch_lives?.length && (
        <section className="section">
          <SectionHead
            title="Branch lifelines"
            aside={<span className="muted small">when each branch was worked on</span>}
          />
          <BranchLives lives={p.branch_lives} dates={p.data.map((d) => d.date)} />
        </section>
      )}
      {p.branch_work?.length ? (
        <>
          <BranchCosts work={p.branch_work} personal={personal} />
          <section className="section">
            <SectionHead title="Languages" />
            <Ledger items={languages} noun="language" logo="language" />
          </section>
        </>
      ) : (
        <section className="section split two" aria-label="Branches and languages">
          <div>
            <SectionHead title="Branches" aside={<span className="muted small">{p.branches.length}</span>} />
            <Ledger items={p.branches} noun="branch" />
          </div>
          <div>
            <SectionHead title="Languages" />
            <Ledger items={languages} noun="language" logo="language" />
          </div>
        </section>
      )}
      <section className="section">
        <SectionHead title="Files" aside={<span className="muted small">top {p.files.length}</span>} />
        {p.files_hidden && (
          <p className="role-note my-2.5!">This organization hides file names, so only your own files are listed.</p>
        )}
        {p.tree && <Treemap key={p.start + p.end} root={p.tree} />}
        <Ledger items={p.files} noun="file" />
      </section>
      {!personal && <People p={p} />}
    </>
  )
}

type FactsProps = { p: ProjectSummary; personal: boolean; languages: number; cost: number }

function Facts({ p, personal, languages, cost }: FactsProps) {
  const best = busiestDay(p.data)
  const main = p.branches.find((b) => b.name !== 'Other')
  return (
    <Stats>
      <Stat name="Days active" note={`of ${p.data.length}`}>
        {daysCoded(p.data)}
      </Stat>
      <Stat name="Busiest day" note={best && label.weekdayDay(best.date)}>
        {best ? duration(best.total_seconds) : '—'}
      </Stat>
      <Stat name="Main branch" title={main?.name} note={main && `${Math.round(main.percent)}%`}>
        <span className="stat-name">{main?.name ?? '—'}</span>
      </Stat>
      <Stat name={personal ? 'Languages' : 'People'}>{personal ? languages : p.members.length}</Stat>
      <AiSpend cost={cost} seconds={p.cumulative_total.seconds} />
    </Stats>
  )
}

function People({ p }: { p: ProjectSummary }) {
  const total = p.cumulative_total.seconds
  const people: Item[] = p.members.map((m) => ({
    name: m.username,
    total_seconds: m.total_seconds,
    percent: (m.total_seconds / total) * 100,
  }))
  return (
    <section className="section">
      <SectionHead title="People" />
      {p.scope === 'self' && (
        <p className="role-note my-2.5!">This organization shows member totals to admins only, so you see your own.</p>
      )}
      <Ledger items={people} noun="person" />
    </section>
  )
}
