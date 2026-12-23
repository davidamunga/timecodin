import { Country } from '../../components/country'
import { SectionHead } from '../../components/masthead'
import type { Leaderboard } from '../../lib/api'
import type { BoardView } from '../../lib/board-search'
import { duration, plural } from '../../lib/format'
import { BoardLink } from './board-link'

type Props = { rows: Leaderboard['countries']; view: BoardView; org?: string }

/** Countries by the time their people coded together. */
export function Countries({ rows, view, org }: Props) {
  const max = Math.max(1, ...rows.map((r) => r.total_seconds))
  return (
    <section className="section">
      <SectionHead title="Countries" aside={<span className="muted small">all their time together</span>} />
      <ol className="country-list">
        {rows.map((r) => (
          <li key={r.code}>
            <BoardLink {...view} org={org} country={r.code}>
              <Country code={r.code} />
            </BoardLink>
            <span className="time-track" aria-hidden>
              <i style={{ width: `${(r.total_seconds / max) * 100}%` }} />
            </span>
            <span className="num">{duration(r.total_seconds)}</span>
            <span className="num muted small">{plural(r.people, 'person', 'people')}</span>
          </li>
        ))}
      </ol>
    </section>
  )
}
