import { useQuery } from '@tanstack/react-query'
import { RouterButton } from '@/components/ui/router-button'
import { placeName } from '../../lib/board-address'
import type { BoardView } from '../../lib/board-search'
import { configQuery, meQuery, profileQuery } from '../../lib/queries'

type Props = { view: BoardView; language?: string; empty: boolean }

/** Asks a visitor to join the leaderboard they are looking at. Someone who is
 * on it already isn't asked. */
export function BoardInvite({ view, language, empty }: Props) {
  const { data: me, isPending } = useQuery(meQuery)
  const { data: profile } = useQuery({ ...profileQuery, enabled: !!me })
  const { data: config } = useQuery(configQuery)
  if (!config || isPending || (me && (!profile || profile.leaderboard || profile.off_leaderboard))) return null

  const place = view.country && placeName(view.country)
  const { country, language: slug } = view
  const join = `/leaderboard/join?${new URLSearchParams({ ...(country && { country }), ...(slug && { language: slug }) })}`
  return (
    <section className="board-invite" aria-label="Join the leaderboard">
      <h2>{empty ? beFirst(place, language) : question(place, language)}</h2>
      <p>TimeCodin counts your coding time from the editor you already use. One command sets it up.</p>
      {me ? (
        <RouterButton to="/leaderboard/join" search={{ country, language: slug }}>
          Get on the board
        </RouterButton>
      ) : (
        <div className="invite-actions">
          <RouterButton to="/login" search={{ next: join, signup: config.signup || undefined }}>
            {config.signup ? 'Get on the board' : 'Sign in to join'}
          </RouterButton>
          {config.signup && (
            <RouterButton to="/login" search={{ next: join }} variant="ghost">
              I have an account
            </RouterButton>
          )}
        </div>
      )}
    </section>
  )
}

function question(place?: string, language?: string) {
  if (place && language) return `Write ${language} in ${place}?`
  if (place) return `Code in ${place}?`
  return language ? `Write ${language}?` : 'Where do you stand?'
}

function beFirst(place?: string, language?: string) {
  if (place && language) return `Be the first ${language} coder in ${place}`
  if (place) return `Be the first coder in ${place}`
  return language ? `Be the first ${language} coder` : 'Be the first on the board'
}
