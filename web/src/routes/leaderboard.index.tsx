import { createFileRoute } from '@tanstack/react-router'
import { PublicBoard } from '../features/community/public-board'
import { boardDays } from '../lib/board-search'

export const Route = createFileRoute('/leaderboard/')({ validateSearch: boardDays, component: WholeBoard })

function WholeBoard() {
  return <PublicBoard view={Route.useSearch()} />
}
