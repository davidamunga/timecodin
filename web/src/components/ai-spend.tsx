import { money, spendNote } from '../lib/agents'
import { Stat } from './ui/stats'

/** What coding agents cost beside the time coded. A dash until that is known, and
 * when it is nothing, so the figures beside it keep their places. */
export function AiSpend({ cost, seconds }: { cost: number; seconds: number }) {
  return (
    <Stat
      name="AI spend"
      note={cost > 0 && seconds >= 3600 && `${money(cost / (seconds / 3600))}/h`}
      title={spendNote()}
    >
      {cost > 0 ? money(cost) : '—'}
    </Stat>
  )
}
