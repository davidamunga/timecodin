import { barY, defineChart } from '@tanstack/charts'
import { Chart } from '@tanstack/charts/react'
import { scaleBand } from '@tanstack/charts/scales/band'
import { scaleLinear } from '@tanstack/charts/scales/linear'
import { tooltip } from '@tanstack/charts/tooltip'
import { useMemo } from 'react'
import type { DaySummary } from '../lib/api'
import { duration, label, merge } from '../lib/format'

const SERIES = 5 // named projects; the rest fold into "Other"

type Row = { slot: string; project: string; hours: number; secs: number }

/** Days for short ranges; weeks once there are too many bars to read. */
function buckets(days: DaySummary[]) {
  if (days.length <= 31) {
    const short = days.length <= 7
    return days.map((d) => ({ slot: short ? label.weekdayDay(d.date) : label.monthDay(d.date), days: [d] }))
  }
  const out: { slot: string; days: DaySummary[] }[] = []
  for (let i = 0; i < days.length; i += 7) {
    const chunk = days.slice(i, i + 7)
    out.push({ slot: label.monthDay(chunk[0].date), days: chunk })
  }
  return out
}

type Dimension = 'projects' | 'languages'
const NOUN: Record<Dimension, string> = { projects: 'project', languages: 'language' }

export function DailyChart({ days, by = 'projects' }: { days: DaySummary[]; by?: Dimension }) {
  const { definition, legend, unit } = useMemo(() => {
    const ranked = merge(days, (d) => d[by])
    const named = ranked.slice(0, SERIES).map((p) => p.name)
    const hasOther = ranked.length > SERIES
    const series = hasOther ? [...named, 'Other'] : named
    const slots = buckets(days)

    const rows: Row[] = []
    for (const b of slots) {
      const per = new Map<string, number>(series.map((s) => [s, 0]))
      for (const d of b.days) {
        for (const p of d[by]) {
          const key = named.includes(p.name) ? p.name : 'Other'
          per.set(key, (per.get(key) ?? 0) + p.total_seconds)
        }
      }
      for (const s of series) {
        const secs = per.get(s) ?? 0
        rows.push({ slot: b.slot, project: s, secs, hours: secs / 3600 })
      }
    }

    const definition = defineChart({
      marks: [barY(rows, { x: 'slot', y: 'hours', color: 'project' })],
      scales: {
        x: { scale: () => scaleBand<string>().padding(slots.length > 14 ? 0.12 : 0.28) },
        y: {
          scale: scaleLinear,
          nice: true,
          grid: true,
          axis: { label: 'Hours', ticks: { format: (v: number) => `${v}h` } },
        },
      },
      color: { domain: series },
      tooltip: {
        use: tooltip,
        format: (point) => {
          const r = point.datum as Row
          return `${r.slot} · ${r.project}: ${duration(r.secs)}`
        },
      },
    })

    const totals = new Map(ranked.map((p) => [p.name, p.total_seconds]))
    const otherSecs = ranked.slice(SERIES).reduce((n, p) => n + p.total_seconds, 0)
    const legend = series.map((s, i) => ({ name: s, secs: s === 'Other' ? otherSecs : (totals.get(s) ?? 0), i }))
    return { definition, legend, unit: slots.length === days.length ? 'day' : 'week' }
  }, [days, by])

  if (legend.length === 0) return null

  return (
    <figure className="plate">
      <figcaption className="plate-caption">
        <h2>Hours per {unit}</h2>
        <span className="muted small">by {NOUN[by]}</span>
      </figcaption>
      <div className="chart-host">
        <Chart
          definition={definition}
          height={260}
          ariaLabel={`Hours coded per ${unit}, by ${NOUN[by]}`}
          ariaDescription={legend.map((l) => `${l.name}: ${duration(l.secs)}`).join('; ')}
        />
      </div>
      {/* Direct labels: colour is never the only way to tell series apart. */}
      <ul className="chips" aria-label={`${NOUN[by]}s in this chart`}>
        {legend.map((l) => (
          <li key={l.name} className="legend-item">
            <span className="swatch" style={{ background: `var(--ts-chart-${(l.i % 6) + 1})` }} aria-hidden />
            {l.name}
            <span className="muted num">{duration(l.secs)}</span>
          </li>
        ))}
      </ul>
    </figure>
  )
}
