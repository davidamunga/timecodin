import { createFileRoute, redirect } from '@tanstack/react-router'

/** The address a group had before it left the organization's. */
export const Route = createFileRoute('/o/$org_/groups/$group')({
  beforeLoad: ({ params }) => {
    throw redirect({ to: '/groups/$group', params: { group: params.group }, replace: true })
  },
})
