import { redirect } from '@tanstack/react-router'
import { orgsQuery } from './queries'
import { queryClient } from './query'
import { ui } from './store'

/** The organization the person last worked in, or their personal one. */
export async function homeOrg(username: string) {
  const orgs = await queryClient.fetchQuery(orgsQuery) // fresh after leaving or deleting one
  const last = orgs.find((o) => o.slug === ui.state.lastOrg)
  const personal = orgs.find((o) => o.personal) ?? orgs.find((o) => o.slug === username)
  const target = last ?? personal ?? orgs[0]
  if (!target) throw redirect({ to: '/new' })
  return target.slug
}
