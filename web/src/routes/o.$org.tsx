import { useEffect } from 'react'
import { createFileRoute, Outlet, redirect } from '@tanstack/react-router'
import { useSuspenseQuery } from '@tanstack/react-query'
import { JoinRequests } from '../components/JoinRequests'
import { UpdateBanner } from '../components/UpdateNotice'
import { Shell } from '../components/Shell'
import { queryClient } from '../lib/query'
import { meQuery, orgsQuery, requireUser } from '../lib/session'
import { rememberOrg } from '../lib/store'

export const Route = createFileRoute('/o/$org')({
  beforeLoad: async ({ params }) => {
    await requireUser()
    const orgs = await queryClient.ensureQueryData(orgsQuery)
    // Unknown or not-a-member: the API answers 404 either way, so do we.
    if (!orgs.some((o) => o.slug === params.org)) throw redirect({ to: '/' })
  },
  component: OrgLayout,
})

function OrgLayout() {
  const { org: slug } = Route.useParams()
  const { data: me } = useSuspenseQuery(meQuery)
  const { data: orgs } = useSuspenseQuery(orgsQuery)
  const org = orgs.find((o) => o.slug === slug)

  useEffect(() => rememberOrg(slug), [slug])

  if (!org) return null
  return (
    <Shell username={me.username} demo={me.demo} org={org} orgs={orgs}>
      {!me.demo && <JoinRequests />}
      {me.update && <UpdateBanner org={slug} tag={me.update} />}
      <Outlet />
    </Shell>
  )
}

/** The current org with the caller's role, from the layout's cached list. */
export function useOrg() {
  const { org: slug } = Route.useParams()
  const { data: orgs } = useSuspenseQuery(orgsQuery)
  return orgs.find((o) => o.slug === slug)!
}
