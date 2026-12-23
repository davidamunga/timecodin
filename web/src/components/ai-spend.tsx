import { money, spendNote } from '../lib/agents'
import { Stat } from './ui/stats'

/** What coding agents cost beside the time coded, when they cost anything. */
export function AiSpend({ cost, seconds }: { cost: number; seconds: number }) {
  if (cost <= 0) return null
  return (
    <Stat name="AI spend" note={seconds >= 3600 && `${money(cost / (seconds / 3600))}/h`} title={spendNote()}>
      {money(cost)}
    </Stat>
  )
}
