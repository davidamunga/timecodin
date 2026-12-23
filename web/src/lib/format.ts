import type { DaySummary, Item } from './api'
import { parseDay } from './period.ts'

/** 8100 -> "2h 15m", 540 -> "9m", 20 -> "<1m", 0 -> "0m" */
export function duration(secs: number): string {
  if (secs <= 0) return '0m'
  if (secs < 60) return '<1m'
  const h = Math.floor(secs / 3600)
  const m = Math.floor((secs % 3600) / 60)
  return h > 0 ? `${h.toLocaleString()}h ${m}m` : `${m}m`
}

export function hoursMinutes(secs: number) {
  const total = Math.floor(Math.max(0, secs) / 60) // floor, to agree with duration()
  return { h: Math.floor(total / 60), m: total % 60 }
}

/** Sum a breakdown across days and rank it. */
export function merge(days: DaySummary[], pick: (d: DaySummary) => Item[]): Item[] {
  const totals = new Map<string, Item>()
  let all = 0
  for (const d of days) {
    for (const it of pick(d)) {
      const had = totals.get(it.name)
      totals.set(it.name, { ...it, ...had, total_seconds: (had?.total_seconds ?? 0) + it.total_seconds })
      all += it.total_seconds
    }
  }
  return [...totals.values()]
    .map((it) => ({ ...it, percent: all ? (it.total_seconds / all) * 100 : 0 }))
    .sort((a, b) => b.total_seconds - a.total_seconds)
}

const fmt = (o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(undefined, o)
const weekdayDay = fmt({ weekday: 'short', day: 'numeric' })
const weekdayOnly = fmt({ weekday: 'short' })
const monthDay = fmt({ month: 'short', day: 'numeric' })
const longDay = fmt({ weekday: 'long', month: 'long', day: 'numeric' })

export const label = {
  weekdayDay: (iso: string) => weekdayDay.format(parseDay(iso)),
  weekday: (iso: string) => weekdayOnly.format(parseDay(iso)),
  monthDay: (iso: string) => monthDay.format(parseDay(iso)),
  long: (iso: string) => longDay.format(parseDay(iso)),
  full: (iso: string) => fullDate.format(parseDay(iso)),
  range: (start: string, end: string) => `${monthDay.format(parseDay(start))} – ${monthDay.format(parseDay(end))}`,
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

export const plural = (n: number, one: string, many = `${one}s`) => `${n.toLocaleString()} ${n === 1 ? one : many}`

const fullDate = fmt({ year: 'numeric', month: 'short', day: 'numeric' })
const monthYear = fmt({ month: 'short', year: 'numeric' })
const dayTime = fmt({ month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' })
const dateTime = fmt({ dateStyle: 'long', timeStyle: 'medium' })

/** Moments the API gives as Unix seconds. */
export const at = {
  date: (unix: number) => fullDate.format(unix * 1000),
  monthDay: (unix: number) => monthDay.format(unix * 1000),
  monthYear: (unix: number) => monthYear.format(unix * 1000),
  dayTime: (unix: number) => dayTime.format(unix * 1000),
  dateTime: (unix: number) => dateTime.format(unix * 1000),
  /** "5 min ago", then the date once it is over a day old. */
  ago: (unix: number) => {
    const s = Math.max(0, Date.now() / 1000 - unix)
    if (s < 90) return 'just now'
    if (s < 3600) return `${Math.round(s / 60)} min ago`
    if (s < 86400) return `${Math.round(s / 3600)} h ago`
    return fullDate.format(unix * 1000)
  },
  /** "today", "yesterday", "12 days ago", then the date. */
  daysAgo: (unix: number) => {
    const days = Math.floor((Date.now() / 1000 - unix) / 86400)
    if (days < 1) return 'today'
    if (days === 1) return 'yesterday'
    return days < 60 ? `${days} days ago` : fullDate.format(unix * 1000)
  },
}

/** Hours as typed ("1.5", "1,5", "12") to whole minutes, or null when not a number. */
export function minutesFromHours(text: string) {
  const h = Number(text.replace(',', '.'))
  return Number.isFinite(h) && h >= 0 ? Math.round(h * 60) : null
}

/** Side by side, lists stay short: the first few, and the rest as Other. */
export function topItems(items: Item[], n = 5): Item[] {
  if (items.length <= n + 1) return items
  const rest = items.slice(n)
  const sum = (pick: (i: Item) => number) => rest.reduce((a, i) => a + pick(i), 0)
  return [
    ...items.slice(0, n),
    { name: `Other (${rest.length})`, total_seconds: sum((i) => i.total_seconds), percent: sum((i) => i.percent) },
  ]
}

export const daysCoded = (days: DaySummary[]) => days.filter((d) => d.total_seconds > 0).length

export function busiestDay(days: DaySummary[]) {
  const best = days.reduce((a, d) => (d.total_seconds > a.total_seconds ? d : a), days[0])
  return best && best.total_seconds > 0 ? best : null
}

/** 1536 -> "1.5 KB" */
export function bytes(n: number) {
  const units = ['bytes', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024
    i++
  }
  return `${i === 0 ? n : n.toFixed(n < 10 ? 1 : 0)} ${units[i]}`
}
