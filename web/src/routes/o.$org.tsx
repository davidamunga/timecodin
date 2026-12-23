import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Outlet, redirect } from '@tanstack/react-router'
import { useEffect } from 'react'
import { UpdateBanner } from '../components/update-banner'
import { JoinRequests } from '../features/org/join-requests'
import { Shell } from '../features/shell/shell'
import type { OrgListItem } from '../lib/api'
import { joinRequestsQuery, meQuery, orgsQuery } from '../lib/queries'
import { queryClient } from '../lib/query'
import { requireUser } from '../lib/session'
import { rememberOrg } from '../lib/store'

export const Route = createFileRoute('/o/$org')({
  beforeLoad: async ({ params }) => {
    await requireUser()
    // Invitations stand above every page. Asked for beside the list, they cost no time.
    const invited = queryClient.prefetchQuery(joinRequestsQuery)
    const has = (orgs: OrgListItem[]) => orgs.some((o) => o.slug === params.org)
    const known = has(await queryClient.ensureQueryData(orgsQuery))
    await invited
    if (known) return
    // It may have been created or joined since the list was read: ask again.
    // Unknown or not-a-member: the API answers 404 either way, so do we.
    if (!has(await queryClient.fetchQuery({ ...orgsQuery, staleTime: 0 }))) throw redirect({ to: '/' })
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
    <Shell username={me.username} avatar={me.avatar} demo={me.demo} admin={me.admin} org={org} orgs={orgs}>
      {!me.demo && <JoinRequests />}
      {me.update && <UpdateBanner org={slug} tag={me.update} />}
      <Outlet />
    </Shell>
  )
}
