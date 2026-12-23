import { useSuspenseQuery } from '@tanstack/react-query'
import { type ReactNode, useEffect } from 'react'
import { UpdateBanner } from '../../components/update-banner'
import { meQuery, orgsQuery } from '../../lib/queries'
import { rememberOrg } from '../../lib/store'
import { JoinRequests } from '../org/join-requests'
import { Shell } from './shell'

/** What surrounds every page once signed in, for one organization. */
export function AppFrame({ org: slug, children }: { org: string; children: ReactNode }) {
  const { data: me } = useSuspenseQuery(meQuery)
  const { data: orgs } = useSuspenseQuery(orgsQuery)
  const org = orgs.find((o) => o.slug === slug)

  useEffect(() => rememberOrg(slug), [slug])

  if (!org) return null
  return (
    <Shell username={me.username} avatar={me.avatar} demo={me.demo} admin={me.admin} org={org} orgs={orgs}>
      {!me.demo && <JoinRequests />}
      {me.update && <UpdateBanner org={slug} tag={me.update} />}
      {children}
    </Shell>
  )
}
