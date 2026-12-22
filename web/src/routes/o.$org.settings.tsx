import { createFileRoute } from '@tanstack/react-router'
import { Masthead, SectionHead } from '../components/masthead'
import { Appearance } from '../features/settings/appearance'
import { AuditLog } from '../features/settings/audit-log'
import { Counting } from '../features/settings/counting'
import { DeleteOrg } from '../features/settings/delete-org'
import { Identity } from '../features/settings/identity'
import { Visibility } from '../features/settings/visibility'
import { useOrg } from '../hooks/use-org'

export const Route = createFileRoute('/o/$org/settings')({ component: Settings })

function Settings() {
  const org = useOrg()
  const isAdmin = org.role !== 'member'

  // Keyed by organization, so switching never carries one's edits to another.
  return (
    <div className="page" key={org.slug}>
      <Masthead
        crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Settings' }]}
        title="Settings"
      >
        {org.personal
          ? 'Your personal workspace. Create an organization to share time with others.'
          : isAdmin
            ? `How ${org.name} counts and shares time.`
            : `How ${org.name} counts and shares time. Only admins can change these.`}
      </Masthead>

      <section className="section">
        <SectionHead title="Identity" />
        <Identity org={org} disabled={!isAdmin} />
      </section>
      <Counting org={org} disabled={!isAdmin} />
      {!org.personal && (
        <section className="section">
          <SectionHead title="You in this organization" />
          <Visibility slug={org.slug} />
        </section>
      )}
      <section className="section">
        <SectionHead title="Appearance" />
        <Appearance />
      </section>
      {isAdmin && !org.personal && (
        <section className="section">
          <SectionHead title="Activity" />
          <AuditLog org={org.slug} />
        </section>
      )}
      {org.role === 'owner' && !org.personal && <DeleteOrg org={org} />}
    </div>
  )
}
