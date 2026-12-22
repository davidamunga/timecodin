import { SectionHead } from '../../components/masthead'
import type { MemberTotal } from '../../lib/api'
import { duration } from '../../lib/format'

export function Standings({ members, scope, me }: { members: MemberTotal[]; scope: 'all' | 'self'; me: string }) {
  return (
    <section className="section" aria-label="Leaderboard">
      <SectionHead title="Leaderboard" aside={<span className="muted small">days coded, then focus</span>} />
      {scope === 'self' && <p className="role-note">Member totals are for admins here, so this is you.</p>}
      <ol className="standings">
        {members.map((m, i) => (
          <li key={m.username}>
            <span className="place num">
              {i + 1}
              <Move m={m} />
            </span>
            <span className="person">
              <span>
                <span className="who-name">{m.username}</span>
                {m.username === me && <span className="muted"> (you{m.hidden ? ', hidden' : ''})</span>}
                <span className="row-sub block">
                  {duration(m.total_seconds)}
                  {m.top_language ? ` · ${m.top_language}` : ''}
                </span>
              </span>
            </span>
            <span className="standing-score">
              <span className="num">
                <b>{m.active_days}</b> {m.active_days === 1 ? 'day' : 'days'}
              </span>
              <span className="num muted small">{m.focus_sessions ?? 0} focus</span>
            </span>
          </li>
        ))}
      </ol>
    </section>
  )
}

/** Places gained or lost since the period before. */
function Move({ m }: { m: MemberTotal }) {
  if (m.new)
    return (
      <span className="move move-new" title="New this period">
        new
      </span>
    )
  if (!m.move) return null
  const up = m.move > 0
  const places = Math.abs(m.move)
  return (
    <span
      className={up ? 'move move-up' : 'move move-down'}
      title={`${up ? 'Up' : 'Down'} ${places} since the period before`}
    >
      <span aria-hidden>
        {up ? '▲' : '▼'}
        {places}
      </span>
      <span className="sr-only">
        {up ? 'up' : 'down'} {places}
      </span>
    </span>
  )
}
