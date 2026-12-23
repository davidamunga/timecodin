import { createFileRoute, redirect } from '@tanstack/react-router'

/** The address groups had before they left the organization's. */
export const Route = createFileRoute('/o/$org_/groups/')({
  beforeLoad: () => {
    throw redirect({ to: '/groups', replace: true })
  },
})
