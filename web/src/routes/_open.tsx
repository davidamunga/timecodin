import { createFileRoute, Outlet } from '@tanstack/react-router'
import { AppFrame } from '../features/shell/app-frame'
import { homeOrg, loadFrame } from '../lib/home'
import { whoIsHere } from '../lib/session'

/** Pages with one address for everyone, so it can be shared as it stands.
 * Signed in, they open inside the app; signed out, they invite you in. org is
 * the organization the app shows around them, and missing for visitors. */
export const Route = createFileRoute('/_open')({
  beforeLoad: async (): Promise<{ org?: string }> => {
    const me = await whoIsHere()
    if (!me) return {}
    const [org] = await Promise.all([homeOrg(me.username), loadFrame()])
    return { org }
  },
  component: OpenLayout,
})

function OpenLayout() {
  const { org } = Route.useRouteContext()
  if (!org) return <Outlet />
  return (
    <AppFrame org={org}>
      <Outlet />
    </AppFrame>
  )
}
