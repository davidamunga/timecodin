import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Skeleton } from '@/components/base/skeleton/skeleton'
import { AchievementList, LevelBar } from '../components/achievements'
import { BracedTotal } from '../components/braced-total'
import { Country } from '../components/country'
import { Ledger } from '../components/ledger'
import { RowsSkeleton } from '../components/loading'
import { Wordmark } from '../components/logo'
import { SectionHead } from '../components/masthead'
import { PersonAvatar } from '../components/person-avatar'
import { SiteNav } from '../components/site-nav'
import { SourceNote } from '../components/source-note'
import { StartFree } from '../components/start-free'
import { Language } from '../components/tech-logo'
import { LoadError } from '../components/ui/feedback'
import { Segmented } from '../components/ui/segmented'
import { OpenToWork } from '../features/community/open-to-work'
import { useTitle } from '../hooks/use-title'
import { ApiError, type PublicProfile } from '../lib/api'
import { boardPath } from '../lib/board-address'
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
  useTitle(q.data && `${q.data.display_name || q.data.username}’s coding time`)

  return (
    <>
      <SiteNav />
      <main className="stage public">
        <div className="page">
          <header className="public-head">
            <Link to="/" className="wordmark" aria-label="TimeCodin">
              <Wordmark />
            </Link>
            {q.data && <PersonAvatar username={username} version={q.data.avatar} className="size-16" />}
            {q.isPending && <Skeleton shape="circle" className="size-16" />}
            <h1>
              <bdi>{q.data?.display_name || username}</bdi>
            </h1>
            {q.data?.hireable && <OpenToWork />}
            {q.data && <Who p={q.data} />}
            {q.isPending && (
              <p className="small await" aria-hidden>
                {username}
              </p>
            )}
          </header>

          {q.isError ? (
            q.error instanceof ApiError && q.error.status === 404 ? (
              <>
                <p className="empty-note">There is no public profile called {username}.</p>
                <StartFree
                  title="Is this you?"
                  about="Make an account and share your coding time on a page like this. If you have one, turn sharing on in your account."
                  action="Make your page"
                />
              </>
            ) : (
              <LoadError what="this profile" error={q.error} onRetry={q.refetch} />
            )
          ) : !q.data ? (
            <RowsSkeleton rows={14} label="Loading profile" />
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
            <Link to="/leaderboard/$">Leaderboard</Link>
            {' · '}
            Tracked with TimeCodin: time tracking for Developers and Agents.
          </p>
        </div>
      </main>
      <SourceNote />
    </>
  )
}

/** Who they are, in the words they chose, and how far they have come. */
function Who({ p }: { p: PublicProfile }) {
  const facts = [
    p.display_name && p.username,
    p.level && `Level ${p.level.level}`,
    p.streak && p.streak.current > 1 && `${p.streak.current.toLocaleString()}-day streak`,
  ].filter(Boolean)
  return (
    <>
      {(p.country || facts.length > 0) && (
        <p className="muted small">
          {p.country && (
            <Link to="/leaderboard/$" params={{ _splat: boardPath({ country: p.country }) }} className="board-link">
              <Country code={p.country} />
            </Link>
          )}
          {p.country && facts.length > 0 && ' · '}
          {facts.join(' · ')}
        </p>
      )}
      {p.bio && (
        <p className="public-bio">
          <bdi>{p.bio}</bdi>
        </p>
      )}
    </>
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
              , mostly in{' '}
              <b>
                <Language name={language.name} />
              </b>
            </>
          )}
          .
        </p>
        <p className="muted small">{label.range(p.start, p.end)}</p>
      </section>
      <Spark daily={p.daily} />
      <StartFree
        title="Where did your week go?"
        about="TimeCodin counts your coding time from the editor you already use. One command sets it up."
        action="Track your own time"
      />
      <section className="section split two" aria-label="Languages and editors">
        <div>
          <SectionHead title="Languages" />
          <Ledger items={p.languages} noun="language" logo="language" />
        </div>
        <div>
          <SectionHead title="Editors" />
          <Ledger items={p.editors} noun="editor" logo="editor" />
        </div>
      </section>
      {p.level && p.achievements && (
        <section className="section">
          <SectionHead title="Achievements" />
          <LevelBar level={p.level} />
          <AchievementList items={p.achievements} />
        </section>
      )}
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
