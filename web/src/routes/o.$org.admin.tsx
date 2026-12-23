import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RowsSkeleton } from '../components/loading'
import { Masthead } from '../components/masthead'
import { LoadError } from '../components/ui/feedback'
import { Accounts } from '../features/admin/accounts'
import { ServerActivity } from '../features/admin/server-activity'
import { ServerOverview } from '../features/admin/server-overview'
import { Signups } from '../features/admin/signups'
import { adminQuery, meQuery } from '../lib/queries'

const SECTIONS = [
  { value: undefined, label: 'Overview' },
  { value: 'accounts', label: 'Accounts' },
  { value: 'activity', label: 'Activity' },
  { value: 'settings', label: 'Settings' },
] as const
type Section = (typeof SECTIONS)[number]['value']

export const Route = createFileRoute('/o/$org/admin')({
  validateSearch: (s: Record<string, unknown>): { section?: Section; q?: string } => ({
    section: SECTIONS.find((o) => o.value === s.section)?.value,
    // A username may be a number, which the router reads as one.
    q: String(s.q ?? '').slice(0, 60) || undefined,
  }),
  component: Admin,
})

function Admin() {
  const { data: me } = useSuspenseQuery(meQuery)
  const { org } = Route.useParams()
  const open = me.admin && !me.needs_two_factor
  return (
    <div className="page">
      <Masthead crumbs={[{ label: 'Server' }]} title="Server">
        {me.admin ? 'You run this TimeCodin server.' : 'Only the person who runs this server can open this page.'}
      </Masthead>
      {me.needs_two_factor && (
        <p>
          This server asks its admins to sign in with two steps. Turn on two-step sign-in or add a passkey on{' '}
          <Link to="/o/$org/account" params={{ org }} className="underline">
            your account page
          </Link>
          , and this page opens again.
        </p>
      )}
      {open && <Sections org={org} />}
    </div>
  )
}

function Sections({ org }: { org: string }) {
  const { section, q: search = '' } = Route.useSearch()
  const navigate = Route.useNavigate()
  const q = useQuery(adminQuery)
  return (
    <>
      <nav className="subnav" aria-label="Server">
        {SECTIONS.map((s) => (
          <Link
            key={s.label}
            to="/o/$org/admin"
            params={{ org }}
            search={{ section: s.value }}
            // Without this, Overview, which names no section, is always current.
            activeOptions={{ explicitUndefined: true }}
            resetScroll={false}
          >
            {s.label}
          </Link>
        ))}
      </nav>
      {section === 'activity' ? (
        <ServerActivity />
      ) : !q.data ? (
        q.isError ? (
          <LoadError what="the server’s details" error={q.error} onRetry={q.refetch} />
        ) : (
          <RowsSkeleton rows={6} label="Loading the server’s details" />
        )
      ) : section === 'accounts' ? (
        <Accounts
          view={q.data}
          search={search}
          onSearch={(next) =>
            navigate({ search: { section, q: next || undefined }, replace: true, resetScroll: false })
          }
        />
      ) : section === 'settings' ? (
        <Signups view={q.data} />
      ) : (
        <ServerOverview org={org} view={q.data} />
      )}
    </>
  )
}
