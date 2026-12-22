import { useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'
import { SectionHead } from '../../components/masthead'
import type { Insights } from '../../lib/api'
import { type Colors, projectColors, rankSegments } from '../../lib/colors'
import { duration, label } from '../../lib/format'
import { insightsQuery } from '../../lib/queries'
import { DayBar } from './day-bar'

const hourFmt = new Intl.DateTimeFormat(undefined, { hour: 'numeric' })
const hourName = (h: number) => hourFmt.format(new Date(2026, 0, 1, h))

/** Your week as stacked day timelines, and the hours you tend to code. */
export function Patterns() {
  const q = useQuery(insightsQuery)
  const colors = useMemo(() => projectColors(rankSegments(q.data?.week.flatMap((d) => d.segments) ?? [])), [q.data])
  if (!q.data) return null
  const n = q.data
  if (n.week.every((d) => d.seconds === 0) && n.rhythm.hours.every((h) => h === 0)) return null
  return (
    <section className="section" aria-label="Your patterns">
      <SectionHead title="Your week" aside={<span className="muted small">sessions by hour</span>} />
      <WeekTimeline week={n.week} frozen={n.streak.frozen} colors={colors} />
      <div className="patterns">
        <RhythmClock rhythm={n.rhythm} />
        <CalmDays week={n.week} calm={n.calm} />
      </div>
    </section>
  )
}

export function WeekTimeline({ week, frozen, colors }: { week: Insights['week']; frozen: string[]; colors: Colors }) {
  const now = Date.now() / 1000
  return (
    <ol className="week-rows">
      {week.map((d, i) => (
        <li key={d.date}>
          <span className="week-day">
            {i === week.length - 1 ? 'Today' : label.weekdayDay(d.date)}
            {frozen.includes(d.date) && (
              <span className="week-freeze" title="A streak freeze covered this day">
                frozen
              </span>
            )}
          </span>
          <DayBar
            date={d.date}
            segments={d.segments}
            colors={colors}
            now={i === week.length - 1 ? now : undefined}
            ticks={i === week.length - 1}
            label={`${label.weekdayDay(d.date)}: ${duration(d.seconds)}`}
          />
          <span className="week-total num">
            {d.seconds > 0 ? duration(d.seconds) : '—'}
            {d.focus > 0 && <small>{d.focus} focus</small>}
          </span>
        </li>
      ))}
    </ol>
  )
}

/**
 * How scattered each day was: project switches per hour of coding. Fewer
 * than one an hour, over half an hour or more of coding, is a calm day.
 */
export function CalmDays({ week, calm }: { week: Insights['week']; calm: Insights['calm'] }) {
  const most = Math.max(2, ...week.map((d) => d.switches_per_hour))
  const diff = calm.week - calm.last_week
  return (
    <figure className="calm">
      <div className="calm-bars" role="img" aria-label={`${calm.week} calm days in the last 7`}>
        {week.map((d, i) => (
          <div
            key={d.date}
            className="calm-col"
            title={`${label.weekdayDay(d.date)}: ${d.switches} switches, ${d.switches_per_hour.toFixed(1)} an hour`}
          >
            <span className="calm-track">
              {d.seconds > 0 && (
                <i
                  className={d.calm ? 'calm-fill is-calm' : 'calm-fill'}
                  style={{ height: `${Math.max(8, (d.switches_per_hour / most) * 100)}%` }}
                />
              )}
            </span>
            <span className="calm-day">{i === week.length - 1 ? 'Today' : label.weekday(d.date)}</span>
          </div>
        ))}
      </div>
      <figcaption>
        <b>
          {calm.week} calm {calm.week === 1 ? 'day' : 'days'}
          {diff !== 0 && (
            <span className={diff > 0 ? 'delta-up' : 'delta-down'}>
              {' '}
              {diff > 0 ? '+' : '−'}
              {Math.abs(diff)}
            </span>
          )}
        </b>
        <span className="muted small">
          Bars are project switches per hour. Short bars, highlighted, are days you stayed on one thing.
        </span>
      </figcaption>
    </figure>
  )
}

/**
 * A 24-hour clock with midnight at the top. Each spoke is how much of the last
 * 30 days' coding fell in that hour; the busiest is marked.
 */
export function RhythmClock({ rhythm }: { rhythm: Insights['rhythm'] }) {
  const max = Math.max(...rhythm.hours)
  if (max === 0) return null
  const total = rhythm.hours.reduce((a, b) => a + b, 0)
  const cx = 110
  const inner = 38
  const outer = 96
  const spoke = (h: number) => {
    const a = (h / 24) * Math.PI * 2 - Math.PI / 2
    const len = inner + (rhythm.hours[h] / max) * (outer - inner)
    const w = Math.PI / 24 // half a slot either side
    const pt = (r: number, ang: number) => `${cx + r * Math.cos(ang)},${cx + r * Math.sin(ang)}`
    const a0 = a - w * 0.78
    const a1 = a + w * 0.78
    return `M${pt(inner, a0)} L${pt(len, a0)} A${len},${len} 0 0 1 ${pt(len, a1)} L${pt(inner, a1)} A${inner},${inner} 0 0 0 ${pt(inner, a0)} Z`
  }
  const labelAt = (h: number, text: string) => {
    const a = (h / 24) * Math.PI * 2 - Math.PI / 2
    return (
      <text
        key={h}
        x={cx + (outer + 12) * Math.cos(a)}
        y={cx + (outer + 12) * Math.sin(a) + 3.5}
        textAnchor="middle"
        className="clock-label"
      >
        {text}
      </text>
    )
  }
  const share = Math.round((rhythm.hours[rhythm.peak] / total) * 100)
  return (
    <figure className="rhythm">
      <svg viewBox="0 0 220 220" role="img" aria-label={`Most coding happens around ${hourName(rhythm.peak)}`}>
        <circle cx={cx} cy={cx} r={inner} className="clock-face" />
        <circle cx={cx} cy={cx} r={outer} className="clock-rim" />
        {rhythm.hours.map((v, h) =>
          v > 0 ? (
            // biome-ignore lint/suspicious/noArrayIndexKey: the index is the hour
            <path key={h} d={spoke(h)} className={h === rhythm.peak ? 'clock-spoke peak' : 'clock-spoke'}>
              <title>
                {hourName(h)}: {duration(v)}
              </title>
            </path>
          ) : null,
        )}
        {labelAt(0, hourName(0))}
        {labelAt(6, hourName(6))}
        {labelAt(12, hourName(12))}
        {labelAt(18, hourName(18))}
        <text x={cx} y={cx - 2} textAnchor="middle" className="clock-center">
          {hourName(rhythm.peak)}
        </text>
        <text x={cx} y={cx + 13} textAnchor="middle" className="clock-sub">
          peak
        </text>
      </svg>
      <figcaption>
        <b>{rhythm.label}</b>
        <span className="muted small">
          {share}% of your last {rhythm.days} days’ coding falls between {hourName(rhythm.peak)} and{' '}
          {hourName((rhythm.peak + 1) % 24)}.
        </span>
      </figcaption>
    </figure>
  )
}
