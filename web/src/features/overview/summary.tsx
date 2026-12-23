import { AiSpend } from '../../components/ai-spend'
import { BracedTotal } from '../../components/braced-total'
import { Language } from '../../components/tech-logo'
import { Stat, Stats } from '../../components/ui/stats'
import type { Item, Spend, Summaries } from '../../lib/api'
import { busiestDay, daysCoded, duration, label, percentChange } from '../../lib/format'

const PERIODS: Record<number, string> = { 1: 'day', 7: 'week', 30: 'month', 90: 'quarter' }

/** One sentence that says what kind of period this was, before any numbers. */
function story(active: number, days: number) {
  const share = days ? active / days : 0
  const kind = share >= 0.85 ? 'A steady' : share >= 0.5 ? 'An on-and-off' : active > 0 ? 'A quiet' : 'An empty'
  return `${kind} ${PERIODS[days] ?? 'stretch'}`
}

const topProject = (projects: Item[]) => projects.find((p) => p.name !== 'Other')
const topLanguage = (languages: Item[]) => languages.find((l) => l.name !== 'Other' && l.name !== 'unknown')

type Props = { s: Summaries; projects: Item[]; languages: Item[] }

/** The period in one number and two sentences. */
export function Hero({ s, projects, languages, prev, prevLabel }: Props & { prev?: Summaries; prevLabel: string }) {
  const total = s.cumulative_total.seconds
  const active = daysCoded(s.data)
  const delta = prev ? percentChange(total, prev.cumulative_total.seconds) : null
  const project = active > 0 && topProject(projects)
  const language = active > 0 && topLanguage(languages)
  return (
    <section className="ov-hero" aria-label="Summary">
      <BracedTotal seconds={total} />
      <h1>
        {story(active, s.data.length)}
        {delta !== null && (
          <>
            ,{' '}
            <span title={`Compared with ${prevLabel}`}>
              {delta >= 0 ? 'up' : 'down'} {Math.abs(delta)}%<span className="sr-only"> compared with {prevLabel}</span>
            </span>
          </>
        )}
      </h1>
      <p>
        {active} of {s.data.length} days
        {project && (
          <>
            , most of it on <b>{project.name}</b>
          </>
        )}
        {language && (
          <>
            {' '}
            in <b>{language.name}</b>
          </>
        )}
        .
      </p>
    </section>
  )
}

export function Facts({ s, projects, languages, spend }: Props & { spend?: Spend }) {
  const best = busiestDay(s.data)
  const top = topLanguage(languages)
  return (
    <Stats className="ov-facts">
      <Stat name="Daily average">{duration(s.daily_average_secs)}</Stat>
      <Stat name="Best day" note={best && label.weekdayDay(best.date)}>
        {best ? duration(best.total_seconds) : '—'}
      </Stat>
      <Stat name="Projects">{projects.length}</Stat>
      <Stat name="Top language">{top ? <Language name={top.name} /> : '—'}</Stat>
      {spend && <AiSpend cost={spend.total} unpriced={spend.unpriced_tokens} seconds={s.cumulative_total.seconds} />}
    </Stats>
  )
}
