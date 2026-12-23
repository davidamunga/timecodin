import { BracedTotal } from '../../components/braced-total'
import { Stat, Stats } from '../../components/ui/stats'
import { money, tokens } from '../../lib/agents'
import { sampleWeek } from '../../lib/sample-week'
import { Overlap } from '../agents/overlap'
import { DayBars } from '../overview/day-bars'

const WEEK = sampleWeek()

/** A week drawn by the parts the app itself uses, with made-up figures. */
export function SampleWeek() {
  const t = WEEK.agents
  return (
    <figure className="front-week">
      <section>
        <h2>Your week</h2>
        <BracedTotal seconds={WEEK.seconds} />
        <DayBars days={WEEK.days} spend={WEEK.spend} />
      </section>
      <section>
        <h2>Your agents</h2>
        <Overlap totals={t} team={false} />
        <Stats>
          <Stat name="API cost" note="at list prices">
            {money(t.cost)}
          </Stat>
          <Stat name="Tokens" note={`${t.tools.toLocaleString()} tool calls`}>
            {tokens(t.tokens)}
          </Stat>
        </Stats>
      </section>
      <figcaption className="muted small">Sample data, drawn by the app</figcaption>
    </figure>
  )
}
