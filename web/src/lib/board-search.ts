import type { BoardDays } from './api'

/** What the leaderboard is narrowed to, kept in the address. */
export type BoardSearch = { days?: BoardDays; country?: string; language?: string }

const text = (v: unknown) => (typeof v === 'string' && v ? v : undefined)

export const boardSearch = (s: Record<string, unknown>): BoardSearch => ({
  days: Number(s.days) === 30 ? 30 : undefined,
  country: /^[A-Z]{2}$/.test(String(s.country)) ? String(s.country) : undefined,
  language: text(s.language),
})
