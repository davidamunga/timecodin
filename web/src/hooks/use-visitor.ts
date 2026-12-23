import { useQuery } from '@tanstack/react-query'
import { useSelector } from '@tanstack/react-store'
import { configQuery, hereQuery } from '../lib/queries'
import { ui } from '../lib/store'

/** Who is looking at a public page: a member, a visitor who can sign up, or a
 * visitor to a server with sign-up closed. Unknown for a moment at first. */
export type Visitor = 'member' | 'new' | 'closed' | 'unknown'

export function useVisitor(): Visitor {
  const here = useQuery(hereQuery)
  const { data: config } = useQuery(configQuery)
  const wasHere = useSelector(ui, (s) => s.lastOrg !== null)
  if (here.data) return 'member'
  if (here.data === null) return config ? (config.signup ? 'new' : 'closed') : 'unknown'
  // Someone who worked here before is likely signed in: don't hold a place
  // for a button they won't see.
  return here.isError || wasHere ? 'member' : 'unknown'
}
