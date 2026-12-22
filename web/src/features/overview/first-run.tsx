import { useQuery } from '@tanstack/react-query'
import { RouterButton } from '@/components/ui/router-button'
import { BracedTotal } from '../../components/braced-total'
import { ConnectGuide } from '../../components/connect'
import type { OrgListItem } from '../../lib/api'
import { insightsQuery } from '../../lib/queries'
import { Now } from './now'

/** The empty state explains setup instead of showing zeros. Someone who coded
 * lately keeps their streak and goal; a new account sees only how to start. */
export function FirstRun({ org }: { org: OrgListItem }) {
  const { data } = useQuery(insightsQuery)
  return (
    <>
      {org.personal ? <ConnectGuide /> : <NobodyYet slug={org.slug} />}
      {data?.rhythm.hours.some((x) => x > 0) && <Now team={!org.personal} />}
    </>
  )
}

function NobodyYet({ slug }: { slug: string }) {
  return (
    <section className="hero" aria-label="Get started">
      <BracedTotal seconds={0} />
      <h1 className="lede">Nobody in this organization has recorded time in this period.</h1>
      <RouterButton to="/o/$org/members" params={{ org: slug }} className="mt-2">
        Invite members
      </RouterButton>
    </section>
  )
}
