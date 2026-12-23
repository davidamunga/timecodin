import { useQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useRef } from 'react'
import { LoadError } from '../../components/ui/feedback'
import { duration, label, plural } from '../../lib/format'
import { addDays, dayString, parseDay } from '../../lib/period'
import { summariesQuery } from '../../lib/queries'

const WEEKS = 52 // the current week plus 51 before it: at most 364 days, inside the API's 366-day limit
const monthFmt = new Intl.DateTimeFormat(undefined, { month: 'short' })

/** Monday-based weekday: Mon = 0 … Sun = 6. */
const dow = (d: Date) => (d.getDay() + 6) % 7

function yearRange() {
  const today = new Date()
  const end = dayString(today)
  return { start: addDays(end, -dow(today) - (WEEKS - 1) * 7), end }
}

/** A year of days as a grid of squares, one column per week. Shades come
 * from the user's own spread of days (quartiles), so a light coder and a
 * heavy one both get a readable grid. */
export function ActivityGrid({ slug }: { slug: string }) {
  const rg = useMemo(yearRange, [])
  const q = useQuery({ ...summariesQuery(slug, rg), staleTime: 5 * 60_000 })
  const scroller = useRef<HTMLDivElement>(null)

  const model = useMemo(() => {
    if (!q.data) return null
    const days = q.data.data
    const values = days
      .map((d) => d.total_seconds)
      .filter((v) => v > 0)
      .sort((a, b) => a - b)
    const at = (p: number) => values[Math.min(values.length - 1, Math.floor(p * values.length))] ?? 0
    const cuts = [at(0.25), at(0.5), at(0.75)]
    const level = (v: number) => (v <= 0 ? 0 : v <= cuts[0] ? 1 : v <= cuts[1] ? 2 : v <= cuts[2] ? 3 : 4)

    const cells = days.map((d) => {
      const date = parseDay(d.date)
      return { iso: d.date, secs: d.total_seconds, level: level(d.total_seconds), col: 0, row: dow(date), date }
    })
    // Columns follow calendar weeks from the first Monday.
    const first = cells[0]?.date
    for (const c of cells) c.col = Math.floor((c.date.getTime() - first.getTime()) / (7 * 864e5) + 1e-6)

    const months: { col: number; text: string }[] = []
    let last = -1
    for (const c of cells) {
      const m = c.date.getMonth()
      if (c.row === 0 && m !== last) {
        if (c.col <= WEEKS - 2) months.push({ col: c.col, text: monthFmt.format(c.date) })
        last = m
      }
    }
    // A month with only a week or two on show has no room for its name.
    if (months.length > 1 && months[1].col - months[0].col < 3) months.shift()
    const total = days.reduce((n, d) => n + d.total_seconds, 0)
    const active = values.length
    return { cells, months, total, active }
  }, [q.data])

  // On narrow screens the grid scrolls; start at the most recent weeks.
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs again once the days arrive and give the grid its width
  useEffect(() => {
    const el = scroller.current
    if (el) el.scrollLeft = el.scrollWidth
  }, [model])

  if (q.isError) return <LoadError what="the last 12 months" error={q.error} onRetry={q.refetch} />

  return (
    <section className="section" aria-label="Activity over the last year">
      <div className="section-head">
        <h2>Last 12 months</h2>
        <span className="muted small num">
          {model ? `${duration(model.total)} · ${plural(model.active, 'active day')}` : ' '}
        </span>
      </div>
      <div className="activity-scroll" ref={scroller}>
        <div className="activity" style={{ ['--weeks' as string]: WEEKS }}>
          <div className="activity-months" aria-hidden>
            {model?.months.map((m) => (
              <span key={`${m.col}-${m.text}`} style={{ gridColumn: m.col + 1 }}>
                {m.text}
              </span>
            ))}
          </div>
          <div className="activity-days" aria-hidden>
            <span style={{ gridRow: 1 }}>Mon</span>
            <span style={{ gridRow: 3 }}>Wed</span>
            <span style={{ gridRow: 5 }}>Fri</span>
          </div>
          <div
            className="activity-grid"
            role="img"
            aria-label={
              model
                ? `${plural(model.active, 'active day')} in the last year, ${duration(model.total)} in total`
                : 'Loading activity'
            }
          >
            {model?.cells.map((c) => (
              <i
                key={c.iso}
                data-level={c.level}
                style={{ gridColumn: c.col + 1, gridRow: c.row + 1 }}
                title={`${label.long(c.iso)}: ${c.secs > 0 ? duration(c.secs) : 'no coding'}`}
              />
            ))}
          </div>
        </div>
      </div>
      <div className="activity-legend" aria-hidden>
        <span>Less</span>
        {[0, 1, 2, 3, 4].map((l) => (
          <i key={l} data-level={l} />
        ))}
        <span>More</span>
      </div>
    </section>
  )
}
