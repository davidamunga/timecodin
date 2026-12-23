import { useQuery } from '@tanstack/react-query'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { AppBoard } from '../features/community/app-board'
import { PublicBoard } from '../features/community/public-board'
import { useTitle } from '../hooks/use-title'
import { boardPath, boardTitle, guessLanguage, readBoardPath } from '../lib/board-address'
import { type BoardView, boardPart } from '../lib/board-search'
import { leaderboardQuery, profileQuery, setupQuery } from '../lib/queries'
import { queryClient } from '../lib/query'

/** Every leaderboard: /leaderboard for everyone, /leaderboard/kenya,
 * /leaderboard/go, or /leaderboard/kenya/go. */
export const Route = createFileRoute('/_open/leaderboard/$')({
  validateSearch: (s: Record<string, unknown>): ReturnType<typeof boardPart> & { join?: boolean; mine?: boolean } => ({
    ...boardPart(s),
    // Came here to join, from this leaderboard's public page.
    join: s.join === true || undefined,
    // Asks for the leaderboard of the person's own country.
    mine: s.mine === true || undefined,
  }),
  beforeLoad: async ({ params, search: { mine, ...search }, context }) => {
    // Both decide what stands above the leaderboard, so they come first.
    if (context.org) await Promise.all([queryClient.prefetchQuery(profileQuery), queryClient.prefetchQuery(setupQuery)])
    const path = params._splat ?? ''
    let place = readBoardPath(path) ?? {}
    if (mine && context.org && !path) place = { country: (await queryClient.ensureQueryData(profileQuery)).country }
    const right = boardPath(place)
    if (mine || right !== path)
      throw redirect({ to: '/leaderboard/$', params: { _splat: right }, search, replace: true })
  },
  component: BoardPage,
})

function BoardPage() {
  const { _splat = '' } = Route.useParams()
  const { org } = Route.useRouteContext()
  const { join, mine: _, ...part } = Route.useSearch()
  const navigate = Route.useNavigate()
  const view: BoardView = { ...readBoardPath(_splat), ...part }
  const { data: b } = useQuery(leaderboardQuery(view))
  const missing = !!view.language && b?.language === ''
  const language = view.language && (b?.language || guessLanguage(view.language))
  const title = missing ? 'No such leaderboard' : boardTitle(view.country, language)
  useTitle(title)

  function onView({ days, q, page, ...place }: BoardView) {
    const path = boardPath(place)
    navigate({
      to: '/leaderboard/$',
      params: { _splat: path },
      search: { days, q, page, join },
      // Another leaderboard is another page; the rest only changes this one.
      replace: path === _splat,
      resetScroll: false,
    })
  }

  if (org) return <AppBoard org={org} view={view} title={title} joining={join} onView={onView} />
  return (
    <PublicBoard
      view={view}
      title={title}
      language={language}
      missing={missing}
      empty={!!b && !b.pending && b.people === 0}
      onView={onView}
    />
  )
}
