import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { Country } from '../../components/country'
import { PersonAvatar } from '../../components/person-avatar'
import { Language } from '../../components/tech-logo'
import type { Ranked } from '../../lib/api'
import { boardSlug } from '../../lib/board-address'
import { duration, plural } from '../../lib/format'
import { BoardLink } from './board-link'
import { OpenToWork } from './open-to-work'

/** People in order of time coded. Used by the leaderboard and by groups. */
export function Ranking({
  rows,
  label,
  org,
  actions,
}: {
  rows: Ranked[]
  label: string
  /** Set inside the app, where links stay in it. */
  org?: string
  actions?: (row: Ranked) => ReactNode
}) {
  return (
    <ol className="standings ranking" aria-label={label}>
      {rows.map((r) => (
        <RankedRow key={r.username} row={r} org={org} actions={actions?.(r)} />
      ))}
    </ol>
  )
}

export function RankedRow({ row: r, org, actions }: { row: Ranked; org?: string; actions?: ReactNode }) {
  return (
    <li data-you={r.you || undefined}>
      <span className="place num">{r.rank}</span>
      <span className="person">
        <PersonAvatar username={r.username} version={r.avatar} />
        <span className="min-w-0">
          <PersonName row={r} />
          <RowAbout row={r} org={org} />
        </span>
      </span>
      <span className="standing-score">
        <b className="num">{duration(r.total_seconds)}</b>
        <span className="num muted small">
          {plural(r.active_days, 'day')}
          {r.active_days > 1 && <span className="per-day">{duration(r.total_seconds / r.active_days)} a day</span>}
        </span>
        {actions}
      </span>
    </li>
  )
}

/** Their country and languages, each leading to its own leaderboard. */
function RowAbout({ row: r, org }: { row: Ranked; org?: string }) {
  if (!r.country && r.languages.length === 0) return null
  return (
    <span className="row-sub row-about">
      {r.country && (
        <BoardLink org={org} country={r.country}>
          <Country code={r.country} />
        </BoardLink>
      )}
      {r.languages.map((l) => (
        <BoardLink key={l} org={org} language={boardSlug(l)}>
          <Language name={l} />
        </BoardLink>
      ))}
    </span>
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
      {r.hireable && <OpenToWork />}
      {r.you && <span className="muted small"> (you)</span>}
    </span>
  )
}
