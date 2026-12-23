import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, redirect, useNavigate } from '@tanstack/react-router'
import { Flag } from '../components/country'
import { Masthead } from '../components/masthead'
import { JoinBoard } from '../features/community/join-board'
import { Leaderboard } from '../features/community/leaderboard'
import { boardPath, boardTitle, guessLanguage } from '../lib/board-address'
import { boardSearch, isEverywhere } from '../lib/board-search'
import { leaderboardQuery, profileQuery, setupQuery } from '../lib/queries'
import { queryClient } from '../lib/query'

export const Route = createFileRoute('/o/$org/leaderboard')({
  validateSearch: boardSearch,
  // Opened without saying which, it is the leaderboard of the person's own country.
  beforeLoad: async ({ params, search }) => {
    // Both decide what stands above the leaderboard, so they come first.
    await Promise.all([queryClient.prefetchQuery(profileQuery), queryClient.prefetchQuery(setupQuery)])
    if (search.country || search.language || search.everywhere || search.join) return
    const { country } = await queryClient.ensureQueryData(profileQuery)
    if (country) throw redirect({ to: '/o/$org/leaderboard', params, search: { ...search, country }, replace: true })
  },
  component: BoardPage,
})

function BoardPage() {
  const { org } = Route.useParams()
  const { join, everywhere: _, ...view } = Route.useSearch()
  const navigate = useNavigate({ from: Route.fullPath })
  const { data: b } = useQuery(leaderboardQuery(view))
  const path = boardPath(view)
  return (
    <div className="page">
      <Masthead
        crumbs={[{ label: 'Leaderboard' }]}
        title={
          <>
            {view.country && <Flag code={view.country} />}
            {boardTitle(view.country, view.language && (b?.language || guessLanguage(view.language)))}
          </>
        }
      >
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
        onView={(next) =>
          navigate({
            search: { ...next, join, everywhere: isEverywhere(next) || undefined },
            replace: true,
            resetScroll: false,
          })
        }
      />
    </div>
  )
}
