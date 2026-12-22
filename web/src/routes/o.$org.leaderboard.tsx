import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Masthead } from '../components/masthead'
import { JoinBoard } from '../features/community/join-board'
import { Leaderboard } from '../features/community/leaderboard'
import { boardPath, boardTitle } from '../lib/board-address'
import { boardSearch } from '../lib/board-search'
import { leaderboardQuery } from '../lib/queries'

export const Route = createFileRoute('/o/$org/leaderboard')({ validateSearch: boardSearch, component: BoardPage })

function BoardPage() {
  const { org } = Route.useParams()
  const { join, ...view } = Route.useSearch()
  const navigate = useNavigate({ from: Route.fullPath })
  const { data: b } = useQuery(leaderboardQuery(view.days ?? 7, view.country, view.language))
  const path = boardPath(view)
  return (
    <div className="page">
      <Masthead crumbs={[{ label: 'Leaderboard' }]} title={boardTitle(view.country, view.language && b?.language)}>
        Time coded by people who chose to share it.{' '}
        {path ? (
          <Link
            to="/leaderboard/$"
            params={{ _splat: path }}
            search={{ days: view.days }}
            className="whitespace-nowrap"
          >
            Page to share
          </Link>
        ) : (
          <Link to="/leaderboard" search={{ days: view.days }} className="whitespace-nowrap">
            Page to share
          </Link>
        )}
      </Masthead>
      <JoinBoard org={org} from={join} />
      <Leaderboard
        org={org}
        view={view}
        onView={(next) => navigate({ search: { ...next, join }, replace: true, resetScroll: false })}
      />
    </div>
  )
}
