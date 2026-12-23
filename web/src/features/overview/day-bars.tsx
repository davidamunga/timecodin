import { useMemo } from 'react'
import { money } from '../../lib/agents'
import type { DaySummary, Spend } from '../../lib/api'
import { duration, label, merge } from '../../lib/format'

type Column = { key: string; short: string; long: string; secs: number; cost: number; detail: string }

/** Days for short ranges; weeks once there are too many bars to read. */
function columns(days: DaySummary[], spend?: Spend): Column[] {
  const size = days.length <= 31 ? 1 : 7
  const costs = new Map(spend?.days.map((d) => [d.date, d.cost]))
  const out: Column[] = []
  for (let i = 0; i < days.length; i += size) {
    const chunk = days.slice(i, i + size)
    const first = chunk[0].date
    out.push({
      key: first,
      short: days.length <= 7 ? label.weekdayDay(first) : label.monthDay(first),
      long: chunk.length > 1 ? label.range(first, chunk[chunk.length - 1].date) : label.weekdayDay(first),
      secs: chunk.reduce((n, d) => n + d.total_seconds, 0),
      cost: chunk.reduce((n, d) => n + (costs.get(d.date) ?? 0), 0),
      detail: merge(chunk, (d) => d.projects)
        .slice(0, 3)
        .map((p) => `${p.name} ${duration(p.total_seconds)}`)
        .join(', '),
    })
  }
  return out
}

const describe = (c: Column) =>
  `${c.long}: ${c.secs > 0 ? duration(c.secs) : 'no coding'}${c.detail && ` (${c.detail})`}${c.cost > 0 ? `, ${money(c.cost)} on AI` : ''}`

/** Time per day in one tone: how much, not on what. A bar's projects are in
 * its tooltip, and the By project view splits every bar. What coding agents
 * cost stands under the day, when they cost anything. */
export function DayBars({ days, spend }: { days: DaySummary[]; spend?: Spend }) {
  const cols = useMemo(() => columns(days, spend), [days, spend])
  const most = Math.max(1, ...cols.map((c) => c.secs))
  // Around seven labels fit at any width, counted back from the newest.
  const every = Math.ceil(cols.length / 7)
  return (
    <ol
      className="daybars"
      data-dense={every > 1 || undefined}
      aria-label={days.length <= 31 ? 'Time per day' : 'Time per week'}
    >
      {cols.map((c, i) => (
        <li key={c.key} title={describe(c)}>
          <span className="sr-only">{describe(c)}</span>
          <span className="daybars-plot" aria-hidden>
            {c.secs > 0 && <span className="daybars-value num">{duration(c.secs)}</span>}
            <i
              data-empty={c.secs === 0 || undefined}
              style={{ height: c.secs > 0 ? `${Math.max(2, (c.secs / most) * 100)}%` : 2 }}
            />
          </span>
          <span className="daybars-label" aria-hidden>
            {(cols.length - 1 - i) % every === 0 && <span>{c.short}</span>}
          </span>
          {/* There from the start, as the costs arrive after the hours. */}
          {every === 1 && (
            <span className="daybars-label num" aria-hidden>
              {c.cost > 0 && <span>{money(c.cost)}</span>}
            </span>
          )}
        </li>
      ))}
    </ol>
  )
}
