import { redirect } from '@tanstack/react-router'
import type { Me } from './api'
import { joinRequestsQuery, orgsQuery, setupQuery } from './queries'
import { queryClient } from './query'
import { rememberWelcomed, ui } from './store'

/** Invitations stand above every page. Asked for beside whatever else a page
 * needs first, they cost no time. */
export const loadFrame = () => queryClient.prefetchQuery(joinRequestsQuery)

/** The organization the person last worked in, or their personal one. */
export async function homeOrg(username: string) {
  const orgs = await queryClient.fetchQuery(orgsQuery) // fresh after leaving or deleting one
  const last = orgs.find((o) => o.slug === ui.state.lastOrg)
  const personal = orgs.find((o) => o.personal) ?? orgs.find((o) => o.slug === username)
  const target = last ?? personal ?? orgs[0]
  if (!target) throw redirect({ to: '/new' })
  return target.slug
}

/** Whether to open the setup wizard first: for someone whose time has never
 * arrived, until they finish it or leave it. */
export async function needsWelcome(me: Me) {
  if (me.demo || ui.state.welcomed === me.username) return false
  const { activity } = await queryClient.fetchQuery(setupQuery)
  if (activity) rememberWelcomed(me.username)
  return !activity
}
