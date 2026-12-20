import type { DaySummary, Item } from './api'

/** 8100 -> "2h 15m", 540 -> "9m", 20 -> "<1m", 0 -> "0m" */
export function duration(secs: number): string {
  if (secs <= 0) return '0m'
  if (secs < 60) return '<1m'
  const h = Math.floor(secs / 3600)
  const m = Math.floor((secs % 3600) / 60)
  return h > 0 ? `${h}h ${m}m` : `${m}m`
}

export function hoursMinutes(secs: number) {
  const total = Math.floor(Math.max(0, secs) / 60) // floor, to agree with duration()
  return { h: Math.floor(total / 60), m: total % 60 }
}

/** Sum a breakdown across days and rank it. */
export function merge(days: DaySummary[], pick: (d: DaySummary) => Item[]): Item[] {
  const totals = new Map<string, number>()
  let all = 0
  for (const d of days) {
    for (const it of pick(d)) {
      totals.set(it.name, (totals.get(it.name) ?? 0) + it.total_seconds)
      all += it.total_seconds
    }
  }
  return [...totals]
    .map(([name, total_seconds]) => ({ name, total_seconds, percent: all ? (total_seconds / all) * 100 : 0 }))
    .sort((a, b) => b.total_seconds - a.total_seconds)
}

/** Parse "YYYY-MM-DD" as a local calendar date. */
export function day(iso: string) {
  const [y, m, d] = iso.split('-').map(Number)
  return new Date(y, m - 1, d)
}

const fmt = (o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(undefined, o)
const weekdayDay = fmt({ weekday: 'short', day: 'numeric' })
const weekdayOnly = fmt({ weekday: 'short' })
const monthDay = fmt({ month: 'short', day: 'numeric' })
const longDay = fmt({ weekday: 'long', month: 'long', day: 'numeric' })

export const label = {
  weekdayDay: (iso: string) => weekdayDay.format(day(iso)),
  weekday: (iso: string) => weekdayOnly.format(day(iso)),
  monthDay: (iso: string) => monthDay.format(day(iso)),
  long: (iso: string) => longDay.format(day(iso)),
  range: (start: string, end: string) => `${monthDay.format(day(start))} – ${monthDay.format(day(end))}`,
}

/** Consecutive days with activity, counting back from the last day. A quiet
 * today does not break the streak until the day is over. */
export function streak(days: DaySummary[]) {
  let i = days.length - 1
  if (i >= 0 && days[i].total_seconds === 0) i--
  let n = 0
  for (; i >= 0 && days[i].total_seconds > 0; i--) n++
  return n
}

export function percentChange(now: number, before: number): number | null {
  if (before <= 0) return null
  return Math.round(((now - before) / before) * 100)
}

/** ISO week number, for the "No." in the dateline. */
export function isoWeek(d: Date) {
  const t = new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()))
  const dayNum = t.getUTCDay() || 7
  t.setUTCDate(t.getUTCDate() + 4 - dayNum)
  const yearStart = new Date(Date.UTC(t.getUTCFullYear(), 0, 1))
  return Math.ceil(((t.getTime() - yearStart.getTime()) / 86400000 + 1) / 7)
}

export const initial = (name: string) => name.slice(0, 1)
