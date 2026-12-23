import { createFileRoute, redirect } from '@tanstack/react-router'
import { GroupPage } from '../features/groups/group-page'
import { GroupWelcome } from '../features/groups/group-welcome'
import { ApiError, api, type BoardDays } from '../lib/api'
import { setupQuery } from '../lib/queries'
import { queryClient } from '../lib/query'

/** A group. Signed out, a public one invites you in. A private group looks
 * like a missing one: both ask you to sign in. */
export const Route = createFileRoute('/_open/groups/$group')({
  validateSearch: (s: Record<string, unknown>): { days?: BoardDays } => ({
    days: Number(s.days) === 30 ? 30 : undefined,
  }),
  // Decides what stands above the ranking, so it comes first.
  beforeLoad: ({ context }) => (context.org ? queryClient.prefetchQuery(setupQuery) : undefined),
  loader: async ({ params, context }) => {
    if (context.org) return
    try {
      return await api.peekGroup(params.group)
    } catch (err) {
      if (err instanceof ApiError && err.status === 404)
        throw redirect({ to: '/login', search: { next: `/groups/${params.group}` } })
      throw err
    }
  },
  component: OneGroup,
})

function OneGroup() {
  const { group: slug } = Route.useParams()
  const { days = 7 } = Route.useSearch()
  const navigate = Route.useNavigate()
  const peeked = Route.useLoaderData()
  if (peeked) return <GroupWelcome group={peeked} next={`/groups/${peeked.slug}`} />
  return (
    <GroupPage
      slug={slug}
      days={days}
      onDays={(d) => navigate({ search: { days: d === 30 ? 30 : undefined }, replace: true, resetScroll: false })}
    />
  )
}
