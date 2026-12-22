import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { BracedTotal } from '../components/braced-total'
import { Ledger } from '../components/ledger'
import { RowsSkeleton } from '../components/loading'
import { Wordmark } from '../components/logo'
import { SectionHead } from '../components/masthead'
import { LoadError } from '../components/ui/feedback'
import { Segmented } from '../components/ui/segmented'
import { ApiError, type PublicProfile } from '../lib/api'
import { duration, label } from '../lib/format'
import { publicProfileQuery } from '../lib/queries'

const RANGES = [
  { value: '7', label: 'Week' },
  { value: '30', label: '30 days' },
  { value: '365', label: 'Year' },
] as const
type Days = 7 | 30 | 365

/** A page anyone can open, for people who choose to share their coding time. */
export const Route = createFileRoute('/u/$username')({
  validateSearch: (s: Record<string, unknown>): { days?: Days } => ({
    days: ([7, 30, 365] as const).find((d) => d === Number(s.days)),
  }),
  component: Profile,
})

function Profile() {
  const { username } = Route.useParams()
  const { days = 30 } = Route.useSearch()
  const navigate = useNavigate({ from: Route.fullPath })
  const q = useQuery(publicProfileQuery(username, days))

  return (
    <main className="stage public">
      <div className="page">
        <header className="public-head">
          <Link to="/" className="wordmark" aria-label="TimeCodin">
            <Wordmark />
          </Link>
          <h1>{username}</h1>
          {q.data && <p className="muted small">{label.range(q.data.start, q.data.end)}</p>}
        </header>

        {q.isError ? (
          q.error instanceof ApiError && q.error.status === 404 ? (
            <p className="empty-note">There is no public profile called {username}.</p>
          ) : (
            <LoadError what="this profile" error={q.error} onRetry={q.refetch} />
          )
        ) : !q.data ? (
          <RowsSkeleton rows={6} label="Loading profile" />
        ) : (
          <>
            <div className="page-controls">
              <Segmented
                label="Period"
                value={String(days) as (typeof RANGES)[number]['value']}
                onChange={(v) =>
                  navigate({
                    search: { days: v === '30' ? undefined : (Number(v) as Days) },
                    replace: true,
                    resetScroll: false,
                  })
                }
                options={RANGES}
              />
            </div>
            <Body p={q.data} />
          </>
        )}
        <p className="public-foot muted small">
          Tracked with TimeCodin, a self-hostable time tracker for WakaTime editor plugins.
        </p>
      </div>
    </main>
  )
}

function Body({ p }: { p: PublicProfile }) {
  const language = p.languages[0]
  return (
    <>
      <section className="hero" aria-label="Summary">
        <BracedTotal seconds={p.total_seconds} />
        <p className="lede">
          Coded on <b>{p.active_days}</b> of {p.daily.length} days, {duration(p.total_seconds / p.daily.length)} a day
          on average
          {language && language.name !== 'Other' && (
            <>
              , mostly in <b>{language.name}</b>
            </>
          )}
          .
        </p>
      </section>
      <Spark daily={p.daily} />
      <section className="section split two" aria-label="Languages and editors">
        <div>
          <SectionHead title="Languages" />
          <Ledger items={p.languages} noun="language" />
        </div>
        <div>
          <SectionHead title="Editors" />
          <Ledger items={p.editors} noun="editor" />
        </div>
      </section>
      {p.projects && (
        <section className="section">
          <SectionHead title="Projects" />
          <Ledger items={p.projects} noun="project" />
        </section>
      )}
    </>
  )
}

function Spark({ daily }: { daily: PublicProfile['daily'] }) {
  const max = Math.max(1, ...daily.map((d) => d.total_seconds))
  return (
    <div
      className="spark"
      role="img"
      aria-label={`Time per day over ${daily.length} days, at most ${duration(max)} in one`}
    >
      {daily.map((d) => (
        <i
          key={d.date}
          style={{ height: `${Math.max(d.total_seconds > 0 ? 6 : 2, (d.total_seconds / max) * 100)}%` }}
          title={`${label.long(d.date)}: ${duration(d.total_seconds)}`}
          data-on={d.total_seconds > 0 || undefined}
        />
      ))}
    </div>
  )
}
