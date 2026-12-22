import { LinkButton } from '@/components/base/buttons/link-button'
import { SectionHead } from '../../components/masthead'
import type { Leaderboard } from '../../lib/api'
import { countryName } from '../../lib/countries'
import { duration, plural } from '../../lib/format'

/** Countries by the time their people coded together. */
export function Countries({ rows, onPick }: { rows: Leaderboard['countries']; onPick: (code: string) => void }) {
  const max = Math.max(1, ...rows.map((r) => r.total_seconds))
  return (
    <section className="section">
      <SectionHead title="Countries" aside={<span className="muted small">all their time together</span>} />
      <ol className="country-list">
        {rows.map((r) => (
          <li key={r.code}>
            <LinkButton
              variant="secondary"
              onClick={() => {
                onPick(r.code)
                window.scrollTo({ top: 0 })
              }}
            >
              {countryName(r.code)}
            </LinkButton>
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
