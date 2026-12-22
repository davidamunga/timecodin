import type { CSSProperties } from 'react'
import type { BranchLife } from '../../lib/api'
import { duration, label } from '../../lib/format'

/** One row per branch: a cell per day of the period, darker for more time,
 * joined by a line from the first day of work to the last. */
export function BranchLives({ lives, dates }: { lives: BranchLife[]; dates: string[] }) {
  const peak = Math.max(...lives.flatMap((b) => Object.values(b.days)), 1)
  return (
    <ol className="lifelines" style={{ '--days': dates.length } as CSSProperties}>
      {lives.map((b) => (
        <Life key={b.name} branch={b} dates={dates} peak={peak} />
      ))}
    </ol>
  )
}

function Life({ branch: b, dates, peak }: { branch: BranchLife; dates: string[]; peak: number }) {
  const worked = dates.map((date, i) => ({ date, i, seconds: b.days[date] ?? 0 })).filter((d) => d.seconds > 0)
  const first = worked[0]?.i ?? 0
  const last = worked[worked.length - 1]?.i ?? -1
  const span = last - first + 1
  return (
    <li>
      <span className="lifeline-name" title={b.name}>
        {b.name}
      </span>
      <span
        className="lifeline-track"
        role="img"
        aria-label={`${b.name}: ${duration(b.seconds)} on ${worked.length} of ${span} days`}
      >
        {span > 0 && <i className="lifeline-span" style={{ gridColumn: `${first + 1} / ${last + 2}` }} />}
        {worked.map((d) => (
          <b
            key={d.date}
            style={{ gridColumn: d.i + 1, opacity: 0.25 + 0.75 * Math.sqrt(d.seconds / peak) }}
            title={`${label.weekdayDay(d.date)}: ${duration(d.seconds)}`}
          />
        ))}
      </span>
      <span className="lifeline-total num small">
        {duration(b.seconds)}
        <span className="muted"> · {worked.length === span ? `${span}d` : `${worked.length} of ${span}d`}</span>
      </span>
    </li>
  )
}
