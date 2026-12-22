import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { PersonAvatar } from '../../components/person-avatar'
import type { Ranked } from '../../lib/api'
import { countryName } from '../../lib/countries'
import { duration, plural } from '../../lib/format'

/** People in order of time coded. Used by the leaderboard and by groups. */
export function Ranking({
  rows,
  label,
  actions,
}: {
  rows: Ranked[]
  label: string
  actions?: (row: Ranked) => ReactNode
}) {
  return (
    <ol className="standings ranking" aria-label={label}>
      {rows.map((r) => (
        <RankedRow key={r.username} row={r} actions={actions?.(r)} />
      ))}
    </ol>
  )
}

export function RankedRow({ row: r, actions }: { row: Ranked; actions?: ReactNode }) {
  const about = [r.country && countryName(r.country), r.top_language].filter(Boolean).join(' · ')
  return (
    <li data-you={r.you || undefined}>
      <span className="place num">{r.rank}</span>
      <span className="person">
        <PersonAvatar username={r.username} version={r.avatar} />
        <span className="min-w-0">
          <PersonName row={r} />
          {about && <span className="row-sub block">{about}</span>}
        </span>
      </span>
      <span className="standing-score">
        <b className="num">{duration(r.total_seconds)}</b>
        <span className="num muted small">{plural(r.active_days, 'day')}</span>
        {actions}
      </span>
    </li>
  )
}

/** The name they picked, always with the username that can't be copied. */
function PersonName({ row: r }: { row: Ranked }) {
  const name = <bdi className="who-name">{r.display_name || r.username}</bdi>
  return (
    <span className="ranked-name">
      {r.public ? (
        <Link to="/u/$username" params={{ username: r.username }}>
          {name}
        </Link>
      ) : (
        name
      )}
      {r.display_name && <span className="muted small"> {r.username}</span>}
      {r.role === 'owner' && <span className="muted small"> · owner</span>}
      {r.you && <span className="muted small"> (you)</span>}
    </span>
  )
}
