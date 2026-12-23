import { SectionHead } from '../../components/masthead'
import type { Insights } from '../../lib/api'
import { duration, label } from '../../lib/format'

const hourFmt = new Intl.DateTimeFormat(undefined, { hour: 'numeric' })
const hourName = (h: number) => hourFmt.format(new Date(2026, 0, 1, h))

/** The hours you tend to code, and how scattered your days were. */
export function Patterns({ insights }: { insights: Insights }) {
  const rhythm = insights.rhythm.hours.some((x) => x > 0)
  const week = insights.week.some((d) => d.seconds > 0)
  if (!rhythm && !week) return null
  return (
    <section className="section" aria-label="When you code">
      <SectionHead
        title="When you code"
        aside={<span className="muted small">Last {insights.rhythm.days} days</span>}
      />
      <div className="pr-patterns">
        {rhythm && <RhythmClock rhythm={insights.rhythm} />}
        {week && <CalmDays week={insights.week} calm={insights.calm} />}
      </div>
    </section>
  )
}

/**
 * How scattered each day was: project switches per hour of coding. Fewer
 * than one an hour, over half an hour or more of coding, is a calm day.
 */
function CalmDays({ week, calm }: { week: Insights['week']; calm: Insights['calm'] }) {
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
function RhythmClock({ rhythm }: { rhythm: Insights['rhythm'] }) {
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
