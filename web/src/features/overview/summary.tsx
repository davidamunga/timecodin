import { BracedTotal } from '../../components/braced-total'
import { Hint } from '../../components/ui/hint'
import { money, spendNote } from '../../lib/agents'
import type { Item, Spend, Summaries } from '../../lib/api'
import { daysCoded, duration, percentChange } from '../../lib/format'

const PERIODS: Record<number, string> = { 1: 'day', 7: 'week', 30: 'month', 90: 'quarter' }

/** One sentence that says what kind of period this was, before any numbers. */
function story(active: number, days: number) {
  const share = days ? active / days : 0
  const kind = share >= 0.85 ? 'A steady' : share >= 0.5 ? 'An on-and-off' : active > 0 ? 'A quiet' : 'An empty'
  return `${kind} ${PERIODS[days] ?? 'stretch'}`
}

const topProject = (projects: Item[]) => projects.find((p) => p.name !== 'Other')
const topLanguage = (languages: Item[]) => languages.find((l) => l.name !== 'Other' && l.name !== 'unknown')

/** The period in one number and a few words: what kind it was, a usual day,
 * where the time went and what coding agents cost. */
export function Hero({
  s,
  projects,
  languages,
  prev,
  prevLabel,
  prevLoading,
  spend,
}: {
  s: Summaries
  projects: Item[]
  languages: Item[]
  prev?: Summaries
  prevLabel: string
  prevLoading: boolean
  spend?: Spend
}) {
  const total = s.cumulative_total.seconds
  const active = daysCoded(s.data)
  const delta = prev ? percentChange(total, prev.cumulative_total.seconds) : null
  const project = active > 0 && topProject(projects)
  const language = active > 0 && topLanguage(languages)
  const average = active > 1 // one day coded has no usual day
  return (
    <section className="ov-hero" aria-label="Summary">
      <BracedTotal seconds={total} />
      <h1>
        {story(active, s.data.length)}
        {prevLoading && (
          <span className="await" aria-hidden>
            , down 00%
          </span>
        )}
        {delta !== null && (
          <>
            ,{' '}
            <span title={`Compared with ${prevLabel}`}>
              {delta >= 0 ? 'up' : 'down'} {Math.abs(delta)}%<span className="sr-only"> compared with {prevLabel}</span>
            </span>
          </>
        )}
      </h1>
      <div className="ov-words">
        <p className="ov-story">
          {total === 0 ? (
            'No time recorded.'
          ) : (
            <>
              {average && `About ${duration(s.daily_average_secs)} a day`}
              {(project || language) && (average ? ', most of it' : 'Most of it')}
              {project && (
                <>
                  {' '}
                  on <b>{project.name}</b>
                </>
              )}
              {language && (
                <>
                  {' '}
                  in <b>{language.name}</b>
                </>
              )}
              {(average || project || language) && '.'}
            </>
          )}
        </p>
        <p className="ov-ai">
          {spend && spend.total > 0 && (
            <Hint text={spendNote(spend.unpriced_tokens)}>
              <b className="num">{money(spend.total)}</b> on AI
            </Hint>
          )}
        </p>
      </div>
    </section>
  )
}
