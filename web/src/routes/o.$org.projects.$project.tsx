import { useMemo, useState } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useHotkey } from '@tanstack/react-hotkeys'
import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import { DailyChart } from '../components/DailyChart'
import { Ledger } from '../components/Ledger'
import { Masthead, SectionHead } from '../components/Masthead'
import { Treemap } from '../components/Treemap'
import { ProjectGoalCard } from '../components/Goals'
import { api, rangeEndingToday, type BranchLife, type Item, type ProjectSummary } from '../lib/api'
import { duration, hoursMinutes, label, merge } from '../lib/format'
import { useOrg } from './o.$org'
import { RowsSkeleton } from '../components/Loading'

export const Route = createFileRoute('/o/$org/projects/$project')({ component: Project })

const RANGES = ['7', '30', '90'] as const
type Range = (typeof RANGES)[number]

function Project() {
  const org = useOrg()
  const { project } = Route.useParams()
  const [range, setRange] = useState<Range>('30')
  const [offset, setOffset] = useState(0)
  const n = Number(range)
  const cur = rangeEndingToday(n, offset * n)
  const q = useQuery({
    queryKey: ['project', org.slug, project, cur.start, cur.end],
    queryFn: () => api.orgProject(org.slug, project, cur.start, cur.end),
    placeholderData: keepPreviousData,
  })

  const pick = (r: Range) => (setRange(r), setOffset(0))
  useHotkey('1', () => pick('7'))
  useHotkey('2', () => pick('30'))
  useHotkey('3', () => pick('90'))
  useHotkey('[', () => setOffset((o) => o + 1))
  useHotkey(']', () => setOffset((o) => Math.max(0, o - 1)))

  const p = q.data

  return (
    <div className="page">
      <Masthead crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Projects' }]} title={project}>
        {p ? label.range(p.start, p.end) : ' '}
      </Masthead>

      <div className="hero" style={{ marginBottom: '2rem' }}>
        <div className="row-actions">
          <button type="button" className="btn btn-quiet btn-sm" onClick={() => setOffset((o) => o + 1)} aria-label="Earlier period">
            ←
          </button>
          <SegmentedControl aria-label="Period" value={range} onValueChange={(v) => v && pick(v as Range)} className="segmented">
            <SegmentedControlIndicator />
            {RANGES.map((r) => (
              <SegmentedControlItem key={r} value={r}>
                {r} days
              </SegmentedControlItem>
            ))}
          </SegmentedControl>
          <button
            type="button"
            className="btn btn-quiet btn-sm"
            onClick={() => setOffset((o) => Math.max(0, o - 1))}
            disabled={offset === 0}
            aria-label="Later period"
          >
            →
          </button>
        </div>
      </div>

      {q.isError ? (
        <p role="alert" className="field-error" style={{ textAlign: 'center' }}>
          Couldn’t load this project. {(q.error as Error).message}
        </p>
      ) : !p ? (
        <RowsSkeleton rows={6} label="Loading this project" />
      ) : p.cumulative_total.seconds === 0 ? (
        <p className="empty-note">No time on {project} in this period. Try a longer range.</p>
      ) : (
        <Breakdown p={p} personal={org.personal} />
      )}
    </div>
  )
}

function Breakdown({ p, personal }: { p: ProjectSummary; personal: boolean }) {
  const total = p.cumulative_total.seconds
  const { h, m } = hoursMinutes(total)
  const languages = useMemo(() => merge(p.data, (d) => d.languages), [p])
  const active = p.data.filter((d) => d.total_seconds > 0).length
  const busiest = p.data.reduce((a, d) => (d.total_seconds > a.total_seconds ? d : a), p.data[0])
  const mainBranch = p.branches.find((b) => b.name !== 'Other')
  const people: Item[] = p.members.map((m) => ({ name: m.username, total_seconds: m.total_seconds, percent: (m.total_seconds / total) * 100 }))

  return (
    <>
      <section className="hero" aria-label="Summary">
        <p className="score num" aria-label={`${duration(total)} in total`}>
          {h}
          <small>h</small>
          {String(m).padStart(2, '0')}
          <small>m</small>
        </p>
      </section>

      <ProjectGoalCard project={p.project} />

      <dl className="stats">
        <div>
          <dt>Days active</dt>
          <dd className="num">
            {active}
            <small>of {p.data.length}</small>
          </dd>
        </div>
        <div>
          <dt>Busiest day</dt>
          <dd className="num">
            {duration(busiest.total_seconds)}
            <small>{label.weekdayDay(busiest.date)}</small>
          </dd>
        </div>
        <div>
          <dt>Main branch</dt>
          <dd className="num" style={{ fontSize: 'var(--step-0)' }} title={mainBranch?.name}>
            {mainBranch ? mainBranch.name : '—'}
            {mainBranch && <small>{Math.round(mainBranch.percent)}%</small>}
          </dd>
        </div>
        <div>
          <dt>{personal ? 'Languages' : 'People'}</dt>
          <dd className="num">{personal ? languages.length : p.members.length}</dd>
        </div>
      </dl>

      <section className="section">
        <DailyChart days={p.data} by="languages" />
      </section>

      {p.branch_lives && p.branch_lives.length > 0 && (
        <section className="section">
          <SectionHead title="Branch lifelines" aside={<span className="muted small">when each branch was worked on</span>} />
          <BranchLives lives={p.branch_lives} dates={p.data.map((d) => d.date)} />
        </section>
      )}

      <section className="section split two">
        <div>
          <SectionHead title="Branches" aside={<span className="muted small">{p.branches.length}</span>} />
          <Ledger items={p.branches} noun="branch" />
        </div>
        <div>
          <SectionHead title="Languages" />
          <Ledger items={languages} noun="language" />
        </div>
      </section>

      <section className="section">
        <SectionHead title="Files" aside={<span className="muted small">top {p.files.length}</span>} />
        {p.files_hidden && (
          <p className="role-note" style={{ margin: '0.6rem 0' }}>
            This organization hides file names, so only your own files are listed.
          </p>
        )}
        {p.tree && <Treemap root={p.tree} />}
        <Ledger items={p.files} noun="file" />
      </section>

      {!personal && (
        <section className="section">
          <SectionHead title="People" />
          {p.scope === 'self' && (
            <p className="role-note" style={{ margin: '0.6rem 0' }}>
              This organization shows member totals to admins only, so you see your own.
            </p>
          )}
          <Ledger items={people} noun="person" />
        </section>
      )}
    </>
  )
}

/** One row per branch: a cell per day of the period, darker for more time,
 * joined by a line from the first day of work to the last. */
function BranchLives({ lives, dates }: { lives: BranchLife[]; dates: string[] }) {
  const peak = Math.max(...lives.flatMap((b) => Object.values(b.days)), 1)
  return (
    <ol className="lifelines" style={{ ['--days' as string]: dates.length }}>
      {lives.map((b) => {
        const active = dates.map((d) => b.days[d] ?? 0)
        const firstIdx = active.findIndex((v) => v > 0)
        const lastIdx = active.length - 1 - [...active].reverse().findIndex((v) => v > 0)
        const worked = active.filter((v) => v > 0).length
        const span = lastIdx - firstIdx + 1
        return (
          <li key={b.name}>
            <span className="lifeline-name" title={b.name}>
              {b.name}
            </span>
            <span className="lifeline-track" aria-label={`${b.name}: ${duration(b.seconds)} on ${worked} of ${span} days`}>
              {firstIdx >= 0 && (
                <i className="lifeline-span" style={{ gridColumn: `${firstIdx + 1} / ${lastIdx + 2}` }} aria-hidden />
              )}
              {active.map((v, i) =>
                v > 0 ? (
                  <b
                    key={dates[i]}
                    style={{ gridColumn: i + 1, opacity: 0.25 + 0.75 * Math.sqrt(v / peak) }}
                    title={`${label.weekdayDay(dates[i])}: ${duration(v)}`}
                  />
                ) : null,
              )}
            </span>
            <span className="lifeline-total num small">
              {duration(b.seconds)}
              <span className="muted">
                {' · '}
                {worked === span ? `${worked}d` : `${worked} of ${span}d`}
              </span>
            </span>
          </li>
        )
      })}
    </ol>
  )
}
