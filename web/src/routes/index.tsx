import { createFileRoute, redirect } from '@tanstack/react-router'
import { FrontPage } from '../features/front/front-page'
import { homeOrg, needsWelcome } from '../lib/home'
import { configQuery } from '../lib/queries'
import { queryClient } from '../lib/query'
import { whoIsHere } from '../lib/session'

// Signed in, "/" opens the organization the user last worked in, or their
// personal one. Someone new is shown how to start instead. Visitors see what
// TimeCodin is, if this server's admin wants that, or else the sign-in form.
export const Route = createFileRoute('/')({
  beforeLoad: async () => {
    const me = await whoIsHere()
    if (me) {
      if (await needsWelcome(me)) throw redirect({ to: '/welcome' })
      throw redirect({ to: '/o/$org', params: { org: await homeOrg(me.username) } })
    }
    const config = await queryClient.fetchQuery(configQuery)
    if (!config.front_page) throw redirect({ to: '/login' })
    return { signup: config.signup }
  },
  component: Front,
})

function Front() {
  const { signup } = Route.useRouteContext()
  return <FrontPage signup={signup} />
}
