import { createFileRoute, redirect } from '@tanstack/react-router'
import { orgsQuery } from '../lib/queries'
import { queryClient } from '../lib/query'
import { requireUser } from '../lib/session'
import { ui } from '../lib/store'

// "/" has no page of its own: open the organization the user last worked in,
// or their personal one.
export const Route = createFileRoute('/')({
  beforeLoad: async () => {
    const me = await requireUser()
    const orgs = await queryClient.fetchQuery(orgsQuery) // fresh after leaving or deleting one
    const last = orgs.find((o) => o.slug === ui.state.lastOrg)
    const personal = orgs.find((o) => o.personal) ?? orgs.find((o) => o.slug === me.username)
    const target = last ?? personal ?? orgs[0]
    if (!target) throw redirect({ to: '/new' })
    throw redirect({ to: '/o/$org', params: { org: target.slug } })
  },
})
