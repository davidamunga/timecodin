import { cx } from '@/utils/cx'
import { money } from '../../lib/agents'
import type { AgentReport } from '../../lib/api'
import { duration, label } from '../../lib/format'

type Day = AgentReport['days'][number]

const describeDay = (d: Day) =>
  `${label.weekdayDay(d.date)}: you ${duration(d.you_seconds)}, agents ${duration(d.agent_seconds)} (${duration(d.alongside_seconds)} together), ${d.turns} prompts${d.cost > 0 ? `, ${money(d.cost)}` : ''}`

/** Your bar and the agents' bar, side by side for each day. */
export function DayLanes({ days }: { days: Day[] }) {
  const top = Math.max(1, ...days.map((d) => Math.max(d.you_seconds, d.agent_seconds)))
  const dense = days.length > 31
  return (
    <ol className={cx('day-lanes', dense && 'dense')} aria-label="Time by day">
      {days.map((d) => (
        <li key={d.date} className="day-lane" title={describeDay(d)}>
          <span className="sr-only">{describeDay(d)}</span>
          <div className="day-lane-bars" aria-hidden>
            <span className="lane-you" style={{ height: `${(d.you_seconds / top) * 100}%` }} />
            <span className="lane-agent" style={{ height: `${(d.agent_seconds / top) * 100}%` }} />
          </div>
          {!dense && (
            <span className="day-lane-label" aria-hidden>
              {label.weekday(d.date)}
            </span>
          )}
        </li>
      ))}
    </ol>
  )
}

const hour = (h: number) => `${String(h).padStart(2, '0')}:00`

/** The day's 24 hours, darker where the agents ran longer. */
export function HourStrip({ hours }: { hours: number[] }) {
  const top = Math.max(1, ...hours)
  const busiest = hours
    .map((s, h) => ({ s, h }))
    .filter((x) => x.s > 0)
    .sort((a, b) => b.s - a.s)
    .slice(0, 3)
  const summary = busiest.length
    ? `Busiest hours: ${busiest.map((x) => `${hour(x.h)}, ${duration(x.s)}`).join('; ')}`
    : 'No agent time'
  return (
    <div className="hour-strip" role="img" aria-label={summary}>
      {hours.map((s, h) => (
        <span
          // biome-ignore lint/suspicious/noArrayIndexKey: the index is the hour
          key={h}
          title={`${hour(h)} · ${duration(s)}`}
          style={{ opacity: s > 0 ? 0.15 + 0.85 * (s / top) : 0.06 }}
        />
      ))}
      <div className="hour-strip-axis muted small">
        {['00', '06', '12', '18', '24'].map((h) => (
          <span key={h}>{h}</span>
        ))}
      </div>
    </div>
  )
}
