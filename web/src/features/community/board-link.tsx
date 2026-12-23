import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { boardPath } from '../../lib/board-address'
import type { BoardView } from '../../lib/board-search'

/** A link to the leaderboard of a country or language. */
export function BoardLink({ children, days, ...place }: BoardView & { children: ReactNode }) {
  return (
    <Link to="/leaderboard/$" params={{ _splat: boardPath(place) }} search={{ days }} className="board-link">
      {children}
    </Link>
  )
}
