import { createFileRoute, redirect } from '@tanstack/react-router'
import { boardSearch, isEverywhere } from '../lib/board-search'
import { homeOrg } from '../lib/home'
import { requireUser } from '../lib/session'

/** Where “Get on the board” leads once signed in: the same leaderboard inside
 * the app, with the country filled in and a button to join. */
export const Route = createFileRoute('/leaderboard/join')({
  validateSearch: boardSearch,
  beforeLoad: async ({ search, location }) => {
    const me = await requireUser(location.href)
    throw redirect({
      to: '/o/$org/leaderboard',
      params: { org: await homeOrg(me.username) },
      search: { ...search, join: search.country, everywhere: isEverywhere(search) || undefined },
      replace: true,
    })
  },
})
