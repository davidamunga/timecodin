import type { BoardDays } from './api'
import { type BoardPlace, boardSlug } from './board-address'

export type BoardView = BoardPlace & { days?: BoardDays }

/** What the leaderboard inside the app is narrowed to, kept in the address.
 * join is the country picked for someone who comes from a public one. */
export type BoardSearch = BoardView & { join?: string }

const code = (v: unknown) => (typeof v === 'string' && /^[A-Z]{2}$/.test(v) ? v : undefined)

export const boardDays = (s: Record<string, unknown>): { days?: BoardDays } => ({
  days: Number(s.days) === 30 ? 30 : undefined,
})

export const boardSearch = (s: Record<string, unknown>): BoardSearch => ({
  ...boardDays(s),
  country: code(s.country),
  // Go, but also 1C or a number, which the router reads as one.
  language: boardSlug(String(s.language ?? '')) || undefined,
  join: code(s.join),
})
