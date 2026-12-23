import { createFileRoute, redirect } from '@tanstack/react-router'
import { homeOrg, needsWelcome } from '../lib/home'
import { requireUser } from '../lib/session'

// "/" has no page of its own: open the organization the user last worked in,
// or their personal one. Someone new is shown how to start instead.
export const Route = createFileRoute('/')({
  beforeLoad: async () => {
    const me = await requireUser()
    if (await needsWelcome(me)) throw redirect({ to: '/welcome' })
    throw redirect({ to: '/o/$org', params: { org: await homeOrg(me.username) } })
  },
})
