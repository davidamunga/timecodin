// The week on the front page. The figures are made up, and they add up: the
// days come to you_seconds, and their costs to cost.

import { addDays, dayString } from './period.ts'

const MIN = 60
const DAYS = [
  { minutes: 136, cost: 0.89 },
  { minutes: 357, cost: 9.71 },
  { minutes: 250, cost: 2.38 },
  { minutes: 157, cost: 14.42 },
  { minutes: 157, cost: 9.32 },
  { minutes: 290, cost: 5.14 },
  { minutes: 310, cost: 12.42 },
]

/** The last whole week, Sunday to Saturday, so the page never looks old. */
export function sampleWeek(today = new Date()) {
  const sunday = addDays(dayString(today), -7 - today.getDay())
  const none = { languages: [], editors: [], operating_systems: [], categories: [], machines: [], projects: [] }
  const days = DAYS.map((d, i) => ({ ...none, date: addDays(sunday, i), total_seconds: d.minutes * MIN }))
  const cost = DAYS.reduce((n, d) => n + d.cost, 0)
  return {
    days,
    seconds: days.reduce((n, d) => n + d.total_seconds, 0),
    spend: {
      total: cost,
      unpriced_tokens: 0,
      days: DAYS.map((d, i) => ({ date: addDays(sunday, i), cost: d.cost })),
      projects: {},
    },
    agents: {
      agent_seconds: 598 * MIN,
      session_seconds: 708 * MIN,
      alongside_seconds: 518 * MIN,
      you_seconds: 1657 * MIN,
      turns: 46,
      tools: 1157,
      tokens: 99_983_999,
      cost,
      unpriced_tokens: 0,
      longest_turn: 80 * MIN,
    },
  }
}
