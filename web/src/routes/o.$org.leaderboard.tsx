import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { Masthead } from '../components/masthead'
import { JoinBoard } from '../features/community/join-board'
import { Leaderboard } from '../features/community/leaderboard'
import { boardSearch } from '../lib/board-search'

export const Route = createFileRoute('/o/$org/leaderboard')({ validateSearch: boardSearch, component: BoardPage })

function BoardPage() {
  const { org } = Route.useParams()
  const search = Route.useSearch()
  const navigate = useNavigate({ from: Route.fullPath })
  return (
    <div className="page">
      <Masthead crumbs={[{ label: 'Leaderboard' }]} title="Leaderboard">
        Time coded by people who chose to share it.
      </Masthead>
      <JoinBoard org={org} />
      <Leaderboard search={search} onSearch={(next) => navigate({ search: next, replace: true, resetScroll: false })} />
    </div>
  )
}
