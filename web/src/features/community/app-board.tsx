import { Flag } from '../../components/country'
import { Masthead } from '../../components/masthead'
import { CopyButton } from '../../components/ui/copy-button'
import { boardPath } from '../../lib/board-address'
import type { BoardView } from '../../lib/board-search'
import { JoinBoard } from './join-board'
import { Leaderboard } from './leaderboard'

type Props = {
  org: string
  view: BoardView
  title: string
  /** Came here to join, so this leaderboard's country is theirs. */
  joining?: boolean
  onView: (next: BoardView) => void
}

/** A leaderboard inside the app. */
export function AppBoard({ org, view, title, joining, onView }: Props) {
  const path = boardPath(view)
  return (
    <div className="page">
      <Masthead
        crumbs={[{ label: 'Leaderboard' }]}
        title={
          <>
            {view.country && <Flag code={view.country} />}
            {title}
          </>
        }
        actions={
          <CopyButton
            key={path}
            label="Copy link"
            text={`${window.location.origin}/leaderboard${path ? `/${path}` : ''}`}
          />
        }
      >
        Time coded by people who chose to share it.
      </Masthead>
      <JoinBoard org={org} from={joining ? view.country : undefined} />
      <Leaderboard view={view} onView={onView} />
    </div>
  )
}
