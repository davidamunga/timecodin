import { useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { useParams } from '@tanstack/react-router'
import type { OrgListItem } from '../lib/api'
import { orgsQuery } from '../lib/queries'

/** The organization in the address, with the caller's role. Only for pages
 * under /o/$org, whose layout has already checked it exists. */
export function useOrg() {
  const slug = useParams({ from: '/o/$org', select: (p) => p.org })
  const { data: orgs } = useSuspenseQuery(orgsQuery)
  const org = orgs.find((o) => o.slug === slug)
  if (!org) throw new Error(`Not a member of ${slug}`)
  return org
}

/** Writes a changed organization into the cached list, so the switcher and
 * every page show it at once. */
export function useStoreOrg(slug: string) {
  const qc = useQueryClient()
  return (next: Partial<OrgListItem>) =>
    qc.setQueryData(orgsQuery.queryKey, (list) => list?.map((o) => (o.slug === slug ? { ...o, ...next } : o)))
}
