// Calendar periods, as the "YYYY-MM-DD" days the API speaks. No imports, so
// `pnpm test` can run it as it is.

export type Period = { start: string; end: string }
export type CompareMode = 'previous' | 'year'

export const MAX_DAYS = 366

const pad = (n: number) => String(n).padStart(2, '0')

/** A date in the browser's own calendar, not UTC's. */
export const dayString = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`

export function parseDay(s: string) {
  const [y, m, d] = s.split('-').map(Number)
  return new Date(y, m - 1, d)
}

export function addDays(s: string, n: number) {
  const d = parseDay(s)
  d.setDate(d.getDate() + n)
  return dayString(d)
}

/** Days in a period, both ends included. */
export const daysBetween = (a: string, b: string) =>
  Math.round((parseDay(b).getTime() - parseDay(a).getTime()) / 86_400_000) + 1

/** The last n days, or the n days ending offset days ago. */
export function rangeEndingToday(days: number, offsetDays = 0, today = new Date()): Period {
  const end = addDays(dayString(today), -offsetDays)
  return { start: addDays(end, 1 - days), end }
}

/** The period to set against p: the same length just before it, or the same
 * dates a year earlier. */
export function comparison(p: Period, mode: CompareMode): Period {
  if (mode === 'year') {
    const back = (s: string) => {
      const d = parseDay(s)
      d.setFullYear(d.getFullYear() - 1)
      return dayString(d)
    }
    return { start: back(p.start), end: back(p.end) }
  }
  const n = daysBetween(p.start, p.end)
  return { start: addDays(p.start, -n), end: addDays(p.start, -1) }
}

/** A typed or linked period made safe: real dates, in order, none after
 * today and at most a year. Null when it can't be. */
export function cleanPeriod(start: unknown, end: unknown, today: string): Period | null {
  const real = (s: unknown): s is string =>
    typeof s === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(s) && dayString(parseDay(s)) === s
  if (!real(start) || !real(end)) return null
  const to = end > today ? today : end
  const from = start > to ? to : start
  return daysBetween(from, to) <= MAX_DAYS ? { start: from, end: to } : null
}
