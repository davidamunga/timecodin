import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Masthead } from '../components/masthead'
import { AskMember } from '../features/org/ask-member'
import { InviteLinks } from '../features/org/invite-links'
import { Roster } from '../features/org/roster'
import { useOrg } from '../hooks/use-org'
import { membersQuery } from '../lib/queries'

export const Route = createFileRoute('/o/$org/members')({ component: Members })

const ROLES = [
  ['owner', 'Everything, including deleting the organization.'],
  ['admin', 'Manages members, teams, folders and settings.'],
  ['member', 'Sees the dashboard, joins teams.'],
]

function Members() {
  const org = useOrg()
  const { data } = useQuery(membersQuery(org.slug))
  const isAdmin = org.role !== 'member'
  return (
    <div className="page" key={org.slug}>
      <Masthead
        crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Members' }]}
        title={
          <>
            Members <span className="muted num">{data?.length ?? ''}</span>
          </>
        }
      >
        People in {org.name}. Roles decide who can change settings; everyone’s own data stays theirs.
      </Masthead>

      {isAdmin && (
        <>
          <InviteLinks slug={org.slug} viewerRole={org.role} />
          <AskMember slug={org.slug} isOwner={org.role === 'owner'} />
        </>
      )}

      <dl className="marginalia role-notes">
        {ROLES.map(([role, note]) => (
          <div key={role}>
            <dt className="eyebrow">{role}</dt>
            <dd>{note}</dd>
          </div>
        ))}
      </dl>

      <Roster org={org} />
    </div>
  )
}
