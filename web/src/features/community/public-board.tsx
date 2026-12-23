import { Link } from '@tanstack/react-router'
import { Flag } from '../../components/country'
import { Wordmark } from '../../components/logo'
import { SiteNav } from '../../components/site-nav'
import { SourceNote } from '../../components/source-note'
import type { BoardView } from '../../lib/board-search'
import { BoardInvite } from './board-invite'
import { Leaderboard } from './leaderboard'

type Props = {
  view: BoardView
  title: string
  language?: string
  /** Nobody has written that language here. */
  missing: boolean
  empty: boolean
  onView: (next: BoardView) => void
}

/** A leaderboard for someone who isn't signed in. */
export function PublicBoard({ view, title, language, missing, empty, onView }: Props) {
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
                  Nobody has written that language here. <Link to="/leaderboard/$">See the whole leaderboard</Link>
                </>
              ) : (
                'Time coded by people who chose to share it'
              )}
            </p>
          </header>
          {!missing && (
            <>
              <BoardInvite view={view} language={language} empty={empty} />
              <Leaderboard view={view} onView={onView} />
            </>
          )}
        </div>
      </main>
      <SourceNote />
    </>
  )
}
