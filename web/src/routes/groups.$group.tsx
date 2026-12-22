import { createFileRoute, redirect } from '@tanstack/react-router'
import { GroupWelcome } from '../features/groups/group-welcome'
import { ApiError, api, type Me } from '../lib/api'
import { homeOrg } from '../lib/home'
import { meQuery } from '../lib/queries'
import { queryClient } from '../lib/query'

const whoIsHere = async (): Promise<Me | undefined> => {
  try {
    return await queryClient.ensureQueryData(meQuery)
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) return undefined
    throw err
  }
}

/** A group's address to share. Signed in, it opens the group; otherwise it
 * invites you to a public one. A private group looks like a missing one: both
 * ask you to sign in. */
export const Route = createFileRoute('/groups/$group')({
  beforeLoad: async ({ params }) => {
    const me = await whoIsHere()
    if (me)
      throw redirect({ to: '/o/$org/groups/$group', params: { org: await homeOrg(me.username), group: params.group } })
  },
  loader: async ({ params }) => {
    try {
      return await api.peekGroup(params.group)
    } catch (err) {
      if (err instanceof ApiError && err.status === 404)
        throw redirect({ to: '/login', search: { next: `/groups/${params.group}` } })
      throw err
    }
  },
  component: PublicInvite,
})

function PublicInvite() {
  const group = Route.useLoaderData()
  return <GroupWelcome group={group} next={`/groups/${group.slug}`} />
}
