import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { RowsSkeleton } from '../components/loading'
import { Masthead, SectionHead } from '../components/masthead'
import { LoadError } from '../components/ui/feedback'
import { Stat, Stats } from '../components/ui/stats'
import { ServerActivity } from '../features/admin/server-activity'
import { Signups } from '../features/admin/signups'
import { UserRow } from '../features/admin/user-row'
import { VersionSection } from '../features/admin/version-section'
import type { AdminView } from '../lib/api'
import { bytes } from '../lib/format'
import { adminQuery, meQuery } from '../lib/queries'

export const Route = createFileRoute('/o/$org/admin')({ component: Admin })

const WEEK = 7 * 86400

function Admin() {
  const { data: me } = useSuspenseQuery(meQuery)
  const { org } = Route.useParams()
  const open = me.admin && !me.needs_two_factor
  const q = useQuery({ ...adminQuery, enabled: !!open })
  return (
    <div className="page">
      <Masthead crumbs={[{ label: 'Server' }]} title="Server">
        {me.admin
          ? 'You run this TimeCodin server. Accounts here are everyone’s; change your own from Account.'
          : 'Only the person who runs this server can open this page.'}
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
      {open &&
        (q.data ? (
          <ServerView v={q.data} />
        ) : q.isError ? (
          <LoadError what="the server’s details" error={q.error} onRetry={q.refetch} />
        ) : (
          <RowsSkeleton rows={6} label="Loading the server’s details" />
        ))}
    </div>
  )
}

function ServerView({ v }: { v: AdminView }) {
  const active = v.users.filter((u) => u.last_seen && Date.now() / 1000 - u.last_seen < WEEK).length
  return (
    <>
      <Stats>
        <Stat name="Accounts">{v.users.length}</Stat>
        <Stat name="Active this week">{active}</Stat>
        <Stat name="Heartbeats">{v.heartbeats.toLocaleString()}</Stat>
        <Stat name="Database">{bytes(v.disk_bytes)}</Stat>
      </Stats>
      <VersionSection view={v} />
      <Signups view={v} />
      <section className="section">
        <SectionHead
          title="Accounts"
          aside={
            <span className="muted small">
              {v.admins_flag ? 'Admins set with -admin' : 'The first account is the admin'}
            </span>
          }
        />
        <ul className="admin-users">
          {v.users.map((u) => (
            <UserRow key={u.id} user={u} />
          ))}
        </ul>
      </section>
      <ServerActivity />
    </>
  )
}
