import { money, tokens } from '../lib/agents'
import { Stat } from './ui/stats'

/** What coding agents cost beside the time coded, when they cost anything. */
export function AiSpend({ cost, unpriced = 0, seconds }: { cost: number; unpriced?: number; seconds: number }) {
  if (cost <= 0) return null
  const missing = unpriced > 0 ? ` ${tokens(unpriced)} tokens from models without a known price are left out.` : ''
  return (
    <Stat
      name="AI spend"
      note={seconds >= 3600 && `${money(cost / (seconds / 3600))}/h`}
      title={`What your coding agents’ tokens would cost at list API prices, and that for each hour coded. On a subscription you pay a flat fee instead.${missing}`}
    >
      {money(cost)}
    </Stat>
  )
}
