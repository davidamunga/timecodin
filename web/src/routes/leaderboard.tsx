import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Wordmark } from '../components/logo'
import { Leaderboard } from '../features/community/leaderboard'
import { boardSearch } from '../lib/board-search'

/** The leaderboard for anyone, signed in or not. */
export const Route = createFileRoute('/leaderboard')({ validateSearch: boardSearch, component: PublicBoard })

function PublicBoard() {
  const search = Route.useSearch()
  const navigate = useNavigate({ from: Route.fullPath })
  return (
    <main className="stage public">
      <div className="page">
        <header className="public-head">
          <Link to="/" className="wordmark" aria-label="TimeCodin">
            <Wordmark />
          </Link>
          <h1>Leaderboard</h1>
          <p className="muted small">Time coded by people who chose to share it</p>
        </header>
        <Leaderboard
          search={search}
          onSearch={(next) => navigate({ search: next, replace: true, resetScroll: false })}
        />
      </div>
    </main>
  )
}
