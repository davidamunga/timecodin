import { createFileRoute, redirect } from '@tanstack/react-router'
import { PublicBoard } from '../features/community/public-board'
import { boardPath, readBoardPath } from '../lib/board-address'
import { boardPart } from '../lib/board-search'

/** One country, one language, or both: /leaderboard/kenya/go. */
export const Route = createFileRoute('/leaderboard/$')({
  validateSearch: boardPart,
  beforeLoad: ({ params, search }) => {
    const path = params._splat ?? ''
    const place = readBoardPath(path)
    const right = place && boardPath(place)
    if (!right) throw redirect({ to: '/leaderboard', search, replace: true })
    if (right !== path) throw redirect({ to: '/leaderboard/$', params: { _splat: right }, search, replace: true })
  },
  component: OneBoard,
})

function OneBoard() {
  const { _splat = '' } = Route.useParams()
  return <PublicBoard view={{ ...readBoardPath(_splat), ...Route.useSearch() }} />
}
