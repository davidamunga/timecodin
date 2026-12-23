import { createFileRoute, Outlet, redirect } from '@tanstack/react-router'
import { AppFrame } from '../features/shell/app-frame'
import type { OrgListItem } from '../lib/api'
import { loadFrame } from '../lib/home'
import { orgsQuery } from '../lib/queries'
import { queryClient } from '../lib/query'
import { requireUser } from '../lib/session'

export const Route = createFileRoute('/o/$org')({
  beforeLoad: async ({ params }) => {
    await requireUser()
    const framed = loadFrame()
    const has = (orgs: OrgListItem[]) => orgs.some((o) => o.slug === params.org)
    const known = has(await queryClient.ensureQueryData(orgsQuery))
    await framed
    if (known) return
    // It may have been created or joined since the list was read: ask again.
    // Unknown or not-a-member: the API answers 404 either way, so do we.
    if (!has(await queryClient.fetchQuery({ ...orgsQuery, staleTime: 0 }))) throw redirect({ to: '/' })
  },
  component: OrgLayout,
})

function OrgLayout() {
  const { org } = Route.useParams()
  return (
    <AppFrame org={org}>
      <Outlet />
    </AppFrame>
  )
}
