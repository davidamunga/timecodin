import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { Flag } from '../../components/country'
import { Wordmark } from '../../components/logo'
import { SiteNav } from '../../components/site-nav'
import { SourceNote } from '../../components/source-note'
import { useTitle } from '../../hooks/use-title'
import { boardPath, boardTitle } from '../../lib/board-address'
import type { BoardView } from '../../lib/board-search'
import { leaderboardQuery } from '../../lib/queries'
import { BoardInvite } from './board-invite'
import { Leaderboard } from './leaderboard'

/** A leaderboard for anyone, signed in or not: everyone, one country, one
 * language, or both. */
export function PublicBoard({ view }: { view: BoardView }) {
  const navigate = useNavigate()
  const { data: b } = useQuery(leaderboardQuery(view))
  const missing = !!view.language && b?.language === ''
  // Until the server says how the language is written, its address will do.
  const language = view.language && (b?.language || view.language.replace(/^./, (c) => c.toUpperCase()))
  const title = missing ? 'No such leaderboard' : boardTitle(view.country, language)
  useTitle(title)

  return (
    <>
      <SiteNav />
      <main className="stage public">
        <div className="page">
          <header className="public-head">
            <Link to="/" className="wordmark" aria-label="TimeCodin">
              <Wordmark />
            </Link>
            <h1>
              {!missing && view.country && <Flag code={view.country} />}
              {title}
            </h1>
            <p className="muted small">
              {missing ? (
                <>
                  Nobody has written that language here. <Link to="/leaderboard">See the whole leaderboard</Link>
                </>
              ) : (
                'Time coded by people who chose to share it'
              )}
            </p>
          </header>
          {!missing && (
            <>
              <BoardInvite view={view} language={language} empty={!!b && !b.pending && b.people === 0} />
              <Leaderboard
                view={view}
                onView={(next) => {
                  const path = boardPath(next)
                  const how = { search: { days: next.days, q: next.q, page: next.page }, resetScroll: false }
                  if (path) navigate({ to: '/leaderboard/$', params: { _splat: path }, ...how })
                  else navigate({ to: '/leaderboard', ...how })
                }}
              />
            </>
          )}
        </div>
      </main>
      <SourceNote />
    </>
  )
}
