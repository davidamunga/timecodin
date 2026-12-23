import { createFileRoute, redirect } from '@tanstack/react-router'
import { boardPath } from '../lib/board-address'
import { boardSearch } from '../lib/board-search'
import { requireUser } from '../lib/session'

/** Where “Get on the board” leads: sign in, then the same leaderboard with
 * the country filled in and a button to join. */
export const Route = createFileRoute('/leaderboard/join')({
  validateSearch: boardSearch,
  beforeLoad: async ({ search, location }) => {
    await requireUser(location.href)
    throw redirect({
      to: '/leaderboard/$',
      params: { _splat: boardPath(search) },
      search: { join: true },
      replace: true,
    })
  },
})
