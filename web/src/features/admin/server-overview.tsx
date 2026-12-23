import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { RowsSkeleton } from '../../components/loading'
import { SectionHead } from '../../components/masthead'
import { LoadError } from '../../components/ui/feedback'
import { Stat, Stats } from '../../components/ui/stats'
import type { AdminView, ServerHealth, ServerProblem } from '../../lib/api'
import { at, bytes } from '../../lib/format'
import { healthQuery } from '../../lib/queries'
import { VersionSection } from './version-section'

const WEEK = 7 * 86400

const count = (n: number, one: string, many: string) => `${n.toLocaleString()} ${n === 1 ? one : many}`

/** How the server is doing, and what its admin should see to. */
export function ServerOverview({ org, view: v }: { org: string; view: AdminView }) {
  const q = useQuery(healthQuery)
  const active = v.users.filter((u) => u.last_seen && Date.now() / 1000 - u.last_seen < WEEK).length
  return (
    <>
      <Stats className="mt-6">
        <Stat name="Accounts">{v.users.length.toLocaleString()}</Stat>
        <Stat name="Active this week">{active.toLocaleString()}</Stat>
        <Stat name="Heartbeats">{v.heartbeats.toLocaleString()}</Stat>
        <Stat name="Database">{bytes(v.disk_bytes)}</Stat>
      </Stats>
      {q.data ? (
        <>
          <Problems org={org} health={q.data} />
          <Health health={q.data} />
        </>
      ) : (
        <>
          <section className="section">
            <SectionHead title="Needs a look" />
            {q.isError ? (
              <LoadError what="the server’s health" error={q.error} onRetry={q.refetch} />
            ) : (
              <p className="muted">Checking…</p>
            )}
          </section>
          {q.isPending && (
            <section className="section">
              <SectionHead title="Health" />
              <RowsSkeleton rows={5} label="Loading the server’s health" />
            </section>
          )}
        </>
      )}
      <VersionSection view={v} />
    </>
  )
}

function Problems({ org, health: h }: { org: string; health: ServerHealth }) {
  const said: Record<ServerProblem, { what: string; more: ReactNode }> = {
    disk_low: {
      what: `The disk has ${bytes(h.disk?.free ?? 0)} left`,
      more: 'When it is full, no time can be saved. Remove old files from the server, or give it a bigger disk.',
    },
    database_big: {
      what: `The database is close to its limit of ${bytes(h.database_limit)}`,
      more: (
        <>
          At the limit, editors keep new time and wait. Raise <code>-max-db-mb</code> if the disk has room.
        </>
      ),
    },
    backup_none: {
      what: 'No backup found',
      more: (
        <>
          Run <code>timecodin backup</code> every night. If you already do, tell the server where the copies go with{' '}
          <code>-backups</code>.
        </>
      ),
    },
    backup_old: {
      what: `The last backup is from ${at.date(h.last_backup)}`,
      more: 'The nightly backup may have stopped. Check it on the server.',
    },
    mail_failed: {
      what: `${count(h.mail?.failed ?? 0, 'email', 'emails')} couldn’t be delivered in the last day`,
      more: 'The address may be wrong, or the mail service refused it. The server’s own log says why.',
    },
    mail_waiting: {
      what: 'Emails have waited for over an hour',
      more: 'The mail service may be down, or the daily limit is used up. They go out once it works again.',
    },
    guessing: {
      what: 'Someone tried wrong passwords or codes again and again in the last day',
      more: (
        <>
          Each account stops taking guesses for a while.{' '}
          <Link to="/o/$org/admin" params={{ org }} search={{ section: 'activity' }}>
            See which accounts
          </Link>
        </>
      ),
    },
    one_step: {
      what: 'Your own account has no second step',
      more: (
        <>
          Whoever learns your password can open this page.{' '}
          <Link to="/o/$org/account" params={{ org }}>
            Turn on two-step sign-in or add a passkey
          </Link>
        </>
      ),
    },
  }
  return (
    <section className="section">
      <SectionHead title="Needs a look" />
      {h.problems.length === 0 ? (
        <p className="muted">Nothing right now.</p>
      ) : (
        <ul className="problems">
          {h.problems.map((p) => (
            <li key={p}>
              <b>{said[p].what}</b>
              <p>{said[p].more}</p>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function Health({ health: h }: { health: ServerHealth }) {
  const mail = h.mail
  return (
    <section className="section">
      <SectionHead title="Health" />
      <dl className="facts">
        <Fact name="Last backup">
          {!h.backups
            ? 'Not known here: Postgres is backed up with its own tools'
            : h.last_backup
              ? at.ago(h.last_backup)
              : 'None found'}
        </Fact>
        {h.disk && (
          <Fact name="Disk">
            {bytes(h.disk.free)} free of {bytes(h.disk.total)}
          </Fact>
        )}
        <Fact name="Database">
          {bytes(h.database)}
          {h.database_limit > 0 && ` of at most ${bytes(h.database_limit)}`}
        </Fact>
        <Fact name="Email">
          {mail
            ? `${mail.sent.toLocaleString()} sent in the last day${mail.limit ? `, of at most ${mail.limit.toLocaleString()}` : ''}${mail.waiting ? ` · ${mail.waiting.toLocaleString()} waiting` : ''}`
            : 'Off'}
        </Fact>
        <Fact name="Running since">{at.dateTime(h.started_at)}</Fact>
      </dl>
    </section>
  )
}

function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div>
      <dt>{name}</dt>
      <dd className="num">{children}</dd>
    </div>
  )
}
