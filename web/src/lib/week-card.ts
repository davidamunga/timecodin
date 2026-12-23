// What a week card says. Drawing it is draw-week-card.ts's job; this part has
// no browser in it, so `pnpm test` can run it as it is.

import { money } from './agents.ts'
import type { AgentReport, DaySummary } from './api'
import { busiestDay, daysCoded, duration, hoursMinutes, label, merge, plural } from './format.ts'
import { daysBetween, type Period, rangeEndingToday } from './period.ts'

export type CardFact = { name: string; value: string }
export type WeekCard = {
  dates: string
  hours: string
  minutes: string
  /** Each day's share of the busiest one, 0 to 1. Only that one has a value. */
  bars: { day: string; share: number; value: string }[]
  facts: CardFact[]
  /** The same in words, for people who can't see the picture. */
  alt: string
}

/** The week on screen when there is one, otherwise the last seven days. */
export const cardWeek = (shown: Period, today = new Date()): Period =>
  daysBetween(shown.start, shown.end) === 7 ? shown : rangeEndingToday(7, 0, today)

/** Never names a project, a computer or a person: only totals and languages. */
export function weekCard(
  days: DaySummary[],
  agents: AgentReport['totals'] | undefined,
  show: { agents: boolean; cost: boolean },
): WeekCard {
  const seconds = days.reduce((n, d) => n + d.total_seconds, 0)
  const { h, m } = hoursMinutes(seconds)
  const best = busiestDay(days)
  const languages = merge(days, (d) => d.languages)
    .filter((l) => l.name !== 'Other' && l.name !== 'Unknown')
    .slice(0, 3)
    .map((l) => l.name)
  const dates = label.range(days[0].date, days[days.length - 1].date)

  const facts: CardFact[] = []
  if (languages.length > 0) facts.push({ name: 'Languages', value: languages.join(', ') })
  facts.push({ name: 'Coded on', value: plural(daysCoded(days), 'day') })
  if (agents && show.agents && agents.agent_seconds > 0) {
    facts.push({ name: 'AI agents', value: duration(agents.agent_seconds) })
  }
  if (agents && show.cost && agents.cost > 0) facts.push({ name: 'AI at list prices', value: money(agents.cost) })

  return {
    dates,
    hours: h.toLocaleString(),
    minutes: String(m).padStart(2, '0'),
    bars: days.map((d) => ({
      day: label.weekday(d.date),
      share: best ? d.total_seconds / best.total_seconds : 0,
      value: d === best ? duration(d.total_seconds) : '',
    })),
    facts,
    alt: `${dates}: ${duration(seconds)} of coding. ${facts.map((f) => `${f.name}: ${f.value}`).join('. ')}.`,
  }
}
