import type { BoardDays } from './api'
import { type BoardPlace, boardSlug } from './board-address'

/** What part of a leaderboard is looked at: who is searched for, and which page. */
export type BoardView = BoardPlace & { days?: BoardDays; q?: string; page?: number }

/** What the leaderboard inside the app is narrowed to, kept in the address.
 * join is the country picked for someone who comes from a public one.
 * everywhere asks for the whole one, as without it the person's own country opens. */
export type BoardSearch = BoardView & { join?: string; everywhere?: boolean }

const code = (v: unknown) => (typeof v === 'string' && /^[A-Z]{2}$/.test(v) ? v : undefined)

export const boardPart = (s: Record<string, unknown>): Pick<BoardView, 'days' | 'q' | 'page'> => ({
  days: Number(s.days) === 30 ? 30 : undefined,
  // A username may be a number, which the router reads as one.
  q:
    String(s.q ?? '')
      .trim()
      .slice(0, 60) || undefined,
  page: Number.isInteger(s.page) && Number(s.page) > 1 ? Number(s.page) : undefined,
})

export const boardSearch = (s: Record<string, unknown>): BoardSearch => ({
  ...boardPart(s),
  country: code(s.country),
  // Go, but also 1C or a number, which the router reads as one.
  language: boardSlug(String(s.language ?? '')) || undefined,
  join: code(s.join),
  everywhere: s.everywhere === true || undefined,
})

/** Whether nothing says which country or language. */
export const isEverywhere = (v: BoardView) => !v.country && !v.language
