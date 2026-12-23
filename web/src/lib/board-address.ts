import { englishNames } from './countries.ts'

// Every country and language has a leaderboard with an address of its own:
// /leaderboard/kenya, /leaderboard/go and /leaderboard/kenya/go. The server
// reads them too, for the page's title and link preview.

/** A country’s code and a language as it is written in an address. */
export type BoardPlace = { country?: string; language?: string }

const LETTERS: Record<string, string> = {
  å: 'a',
  ã: 'a',
  ç: 'c',
  é: 'e',
  í: 'i',
  ô: 'o',
  ü: 'u',
  '#': 'sharp',
  '+': 'p',
}

/** The same as boardSlug in internal/api/boardpage.go. */
export const boardSlug = (name: string) =>
  name
    .toLowerCase()
    .replaceAll('c++', 'cpp')
    .replace(/[’']/g, '')
    .replace(/[åãçéíôü#+]/g, (c) => LETTERS[c] ?? c)
    .split(/[^\p{L}\p{N}]+/u)
    .filter(Boolean)
    .join('-')

const plain = (code: string) => (englishNames.get(code) ?? code).replace(/^the /, '')
const bySlug = new Map([...englishNames.keys()].map((code) => [boardSlug(plain(code)), code]))

/** How a language is likely written, until the server says. */
export const guessLanguage = (slug: string) => slug.replace(/^./, (c) => c.toUpperCase())

/** The part after /leaderboard/, empty for everyone. */
export const boardPath = ({ country, language }: BoardPlace) =>
  [country && boardSlug(plain(country)), language].filter(Boolean).join('/')

/** What an address asks for, or nothing when it makes no sense. */
export function readBoardPath(path: string): BoardPlace | undefined {
  const parts = path.split('/').map(boardSlug).filter(Boolean)
  const country = bySlug.get(parts[0] ?? '')
  const rest = country ? parts.slice(1) : parts
  return rest.length > 1 ? undefined : { country, language: rest[0] }
}

/** “Kenya”, or “the United States”, inside an English sentence. */
export const placeName = (country: string) => englishNames.get(country) ?? country

export function boardTitle(country?: string, language?: string) {
  if (country && language) return `${language} coders in ${placeName(country)}`
  if (country) return `Top coders in ${placeName(country)}`
  return language ? `Top ${language} coders` : 'Coding leaderboard'
}
