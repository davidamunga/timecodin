import type { Insights } from '../../lib/api'
import type { Colors } from '../../lib/colors'
import { duration, label } from '../../lib/format'
import { DayBar } from './day-bar'

/** Your last seven days, each as a timeline from midnight to midnight. */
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
