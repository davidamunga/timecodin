import { createFileRoute } from '@tanstack/react-router'
import { PublicBoard } from '../features/community/public-board'
import { boardPart } from '../lib/board-search'

export const Route = createFileRoute('/leaderboard/')({ validateSearch: boardPart, component: WholeBoard })

function WholeBoard() {
  return <PublicBoard view={Route.useSearch()} />
}
