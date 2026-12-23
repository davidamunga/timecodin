import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { boardPath } from '../../lib/board-address'
import { type BoardView, isEverywhere } from '../../lib/board-search'

/** A link to the leaderboard of a country or language: inside the app when
 * org is given, otherwise its public page. */
export function BoardLink({ org, children, ...view }: BoardView & { org?: string; children: ReactNode }) {
  if (org)
    return (
      <Link
        to="/o/$org/leaderboard"
        params={{ org }}
        search={{ ...view, everywhere: isEverywhere(view) || undefined }}
        className="board-link"
      >
        {children}
      </Link>
    )
  const path = boardPath(view)
  const search = { days: view.days }
  return path ? (
    <Link to="/leaderboard/$" params={{ _splat: path }} search={search} className="board-link">
      {children}
    </Link>
  ) : (
    <Link to="/leaderboard" search={search} className="board-link">
      {children}
    </Link>
  )
}
