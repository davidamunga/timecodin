import type { Segment } from '../../lib/api'
import type { Colors } from '../../lib/colors'
import { duration } from '../../lib/format'

const clock = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' })

/**
 * One day from midnight to midnight, each stretch of coding drawn where it
 * happened and colored by project. Gaps are breaks.
 */
export function DayBar({
  date,
  segments,
  colors,
  now,
  ticks = false,
  label,
}: {
  date: string
  segments: Segment[]
  colors: Colors
  now?: number // unix seconds, to mark the present on today's bar
  ticks?: boolean
  label?: string
}) {
  const [y, m, d] = date.split('-').map(Number)
  const lo = new Date(y, m - 1, d).getTime() / 1000
  const hi = new Date(y, m - 1, d + 1).getTime() / 1000
  const span = hi - lo // 23 or 25 hours on clock-change days
  const pos = (t: number) => ((t - lo) / span) * 100
  const total = segments.reduce((a, s) => a + (s.end - s.start), 0)

  return (
    <div className="daybar" role="img" aria-label={label ?? `${duration(total)} coded in ${segments.length} stretches`}>
      <div className="daybar-track">
        {segments.map((s) => (
          <i
            key={`${s.start} ${s.end} ${s.project}`}
            className={s.manual ? 'is-manual' : undefined}
            style={{
              left: `${pos(s.start)}%`,
              width: `max(2px, ${pos(s.end) - pos(s.start)}%)`,
              background: colors(s.project),
            }}
            title={`${s.project}${s.manual ? ' (added by hand)' : ''} · ${clock.format(s.start * 1000)}–${clock.format(s.end * 1000)} · ${duration(s.end - s.start)}`}
          />
        ))}
        {now !== undefined && now > lo && now < hi && <b className="daybar-now" style={{ left: `${pos(now)}%` }} />}
      </div>
      {ticks && (
        <div className="daybar-ticks" aria-hidden>
          {[0, 6, 12, 18, 24].map((h) => (
            <span key={h} style={{ left: `${(h / 24) * 100}%` }}>
              {h === 24 ? '' : clock.format(new Date(y, m - 1, d, h)).replace(':00', '')}
            </span>
          ))}
        </div>
      )}
    </div>
  )
}
