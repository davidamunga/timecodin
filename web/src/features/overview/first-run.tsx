import { RouterButton } from '@/components/ui/router-button'
import { BracedTotal } from '../../components/braced-total'
import { ConnectGuide } from '../../components/connect'
import type { OrgListItem } from '../../lib/api'

/** The empty state explains setup instead of showing zeros. */
export function FirstRun({ org }: { org: OrgListItem }) {
  return org.personal ? <ConnectGuide /> : <NobodyYet slug={org.slug} />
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
