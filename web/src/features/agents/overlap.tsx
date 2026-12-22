import { BracedTotal } from '../../components/braced-total'
import { Stat, Stats } from '../../components/ui/stats'
import { money, tokens } from '../../lib/agents'
import type { AgentReport } from '../../lib/api'
import { duration } from '../../lib/format'

/** Agent time, and how much of it ran beside yours. */
export function Overlap({ totals: t, team }: { totals: AgentReport['totals']; team: boolean }) {
  const lanes = [
    {
      lane: 'lane-you',
      name: team ? 'People alone' : 'You alone',
      seconds: Math.max(0, t.you_seconds - t.alongside_seconds),
    },
    { lane: 'lane-both', name: 'Together', seconds: t.alongside_seconds },
    { lane: 'lane-agent', name: 'Agents alone', seconds: Math.max(0, t.agent_seconds - t.alongside_seconds) },
  ]
  return (
    <>
      <section className="hero" aria-label="Summary">
        <BracedTotal seconds={t.agent_seconds} of="of agent time" />
        <p className="muted">
          agent time, against {duration(t.you_seconds)} of {team ? 'people’s own' : 'yours'}
        </p>
      </section>
      <section className="lanes" aria-label="How your time and the agents’ time overlapped">
        <div className="lanes-bar" aria-hidden>
          {lanes.some((l) => l.seconds > 0) &&
            lanes.map((l) => <span key={l.lane} className={l.lane} style={{ flexGrow: l.seconds }} />)}
        </div>
        <dl className="lanes-key">
          {lanes.map((l) => (
            <div key={l.lane}>
              <dt>
                <i className={l.lane} />
                {l.name}
              </dt>
              <dd className="num">{duration(l.seconds)}</dd>
            </div>
          ))}
        </dl>
      </section>
    </>
  )
}

export function AgentFacts({ r, team }: { r: AgentReport; team: boolean }) {
  const t = r.totals
  const parallel = t.agent_seconds > 0 ? t.session_seconds / t.agent_seconds : 0
  return (
    <Stats>
      <Stat name="Prompts" note={t.turns > 0 && `${duration(t.session_seconds / t.turns)} each`}>
        {t.turns.toLocaleString()}
      </Stat>
      {team ? (
        <Stat name="People" note="used an agent">
          {(r.members ?? []).filter((m) => m.turns > 0).length}
        </Stat>
      ) : (
        <Stat name="Parallel" note="sessions at once">
          {parallel > 0 ? `${parallel.toFixed(1)}×` : '—'}
        </Stat>
      )}
      <Stat
        name="API cost"
        note={t.unpriced_tokens > 0 ? `+ ${tokens(t.unpriced_tokens)} unpriced` : 'at list prices'}
        title="What the tokens would cost at list API prices. On a subscription you pay a flat fee instead."
      >
        {money(t.cost)}
      </Stat>
      <Stat name="Tokens" note={`${t.tools.toLocaleString()} tool calls`}>
        {tokens(t.tokens)}
      </Stat>
    </Stats>
  )
}
