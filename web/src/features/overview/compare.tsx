import { useMemo } from 'react'
import { RowsSkeleton } from '../../components/loading'
import { SectionHead } from '../../components/masthead'
import { Segmented } from '../../components/ui/segmented'
import type { Summaries } from '../../lib/api'
import { daysCoded, duration, label, merge, percentChange } from '../../lib/format'
import type { CompareMode } from '../../lib/period'

type Row = { name: string; now: number; before: number; show: (v: number) => string }

const named = (s: Summaries) => merge(s.data, (d) => d.projects).filter((p) => p.name !== 'Other')
const time = (v: number) => (v ? duration(v) : '—')

function compareTotals(s: Summaries, prev: Summaries): Row[] {
  return [
    { name: 'Total', now: s.cumulative_total.seconds, before: prev.cumulative_total.seconds, show: duration },
    { name: 'Daily average', now: s.daily_average_secs, before: prev.daily_average_secs, show: duration },
    { name: 'Days coded', now: daysCoded(s.data), before: daysCoded(prev.data), show: String },
    { name: 'Projects', now: named(s).length, before: named(prev).length, show: String },
  ]
}

/** The projects with the most time in either period. */
function compareProjects(s: Summaries, prev: Summaries): Row[] {
  const now = new Map(named(s).map((p) => [p.name, p.total_seconds]))
  const before = new Map(named(prev).map((p) => [p.name, p.total_seconds]))
  return [...new Set([...now.keys(), ...before.keys()])]
    .map((name) => ({ name, now: now.get(name) ?? 0, before: before.get(name) ?? 0, show: time }))
    .sort((a, b) => Math.max(b.now, b.before) - Math.max(a.now, a.before))
    .slice(0, 8)
}

/** This period beside another: the totals, then each project's change. */
export function Compare({
  s,
  prev,
  mode,
  onMode,
}: {
  s: Summaries
  prev?: Summaries
  mode: CompareMode
  onMode: (m: CompareMode) => void
}) {
  return (
    <section className="section compare" aria-label="Comparison">
      <SectionHead
        title="Compare"
        aside={
          <Segmented
            label="Compare with"
            value={mode}
            onChange={onMode}
            options={[
              { value: 'previous', label: 'Period before' },
              { value: 'year', label: 'A year ago' },
            ]}
          />
        }
      />
      {prev ? <CompareTable s={s} prev={prev} /> : <RowsSkeleton rows={4} label="Loading the comparison" />}
    </section>
  )
}

function CompareTable({ s, prev }: { s: Summaries; prev: Summaries }) {
  const totals = useMemo(() => compareTotals(s, prev), [s, prev])
  const projects = useMemo(() => compareProjects(s, prev), [s, prev])
  return (
    <table className="compare-table">
      <thead>
        <tr>
          <th scope="col">
            <span className="sr-only">Measure</span>
          </th>
          <th scope="col">{label.range(s.start, s.end)}</th>
          <th scope="col">{label.range(prev.start, prev.end)}</th>
          <th scope="col">Change</th>
        </tr>
      </thead>
      <tbody>
        {totals.map((r) => (
          <CompareRow key={r.name} {...r} />
        ))}
      </tbody>
      {projects.length > 0 && (
        <tbody>
          <tr className="compare-sep">
            <th scope="rowgroup" colSpan={4}>
              Projects
            </th>
          </tr>
          {projects.map((r) => (
            <CompareRow key={r.name} {...r} />
          ))}
        </tbody>
      )}
    </table>
  )
}

function CompareRow({ name, now, before, show }: Row) {
  return (
    <tr>
      <th scope="row">{name}</th>
      <td className="num">{show(now)}</td>
      <td className="num muted">{show(before)}</td>
      <td className="num">
        <Change now={now} before={before} />
      </td>
    </tr>
  )
}

function Change({ now, before }: { now: number; before: number }) {
  if (before === 0) return now > 0 ? <span className="delta-up">new</span> : <span className="muted">—</span>
  const p = percentChange(now, before) ?? 0
  return <span className={p >= 0 ? 'delta-up' : 'delta-down'}>{`${p >= 0 ? '+' : '−'}${Math.abs(p)}%`}</span>
}
