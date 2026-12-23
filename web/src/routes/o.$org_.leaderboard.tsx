import { createFileRoute, redirect } from '@tanstack/react-router'
import { boardPath } from '../lib/board-address'
import { boardSearch } from '../lib/board-search'

/** The address leaderboards had before each got one without an organization. */
export const Route = createFileRoute('/o/$org_/leaderboard')({
  validateSearch: boardSearch,
  beforeLoad: ({ search: { country, language, days, q, page } }) => {
    throw redirect({
      to: '/leaderboard/$',
      params: { _splat: boardPath({ country, language }) },
      search: { days, q, page },
      replace: true,
    })
  },
})
