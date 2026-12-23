import type { Achievement, Group, GroupView, Item, Leaderboard, PublicProfile, Ranked } from '../lib/api'
import { boardSlug } from '../lib/board-address'
import { countries } from '../lib/countries'
import { demoPeople, manyPeople, worstPeople } from './sample-people'

export const STATES = ['demo', 'worst', 'empty', 'one', 'full'] as const
export type State = (typeof STATES)[number]

const HOUR = 3600
const PAGE = 50 // people on one page of a leaderboard

const people: Record<State, Ranked[]> = {
  demo: demoPeople,
  worst: worstPeople,
  empty: [],
  one: [{ ...demoPeople[0], active_days: 1, total_seconds: 60 }],
  full: manyPeople(1284),
}

const countriesOf = (state: State): Leaderboard['countries'] => {
  if (state === 'empty') return []
  if (state === 'demo') return [{ code: 'KE', people: 4, total_seconds: 92 * HOUR }]
  if (state === 'one') return [{ code: 'KE', people: 1, total_seconds: 60 }]
  if (state === 'full')
    return countries.map(({ value: code }, i) => ({
      code,
      people: 1284 - i * 5,
      total_seconds: (90_000 - i * 361) * HOUR,
    }))
  return [
    { code: 'GS', people: 12_840, total_seconds: 123_456 * HOUR },
    { code: 'VC', people: 1, total_seconds: 60 },
    { code: 'KE', people: 0, total_seconds: 0 },
  ]
}

const languagesOf = (state: State) => {
  if (state === 'empty') return []
  if (state === 'demo' || state === 'one') return ['Go', 'TypeScript', 'Python']
  return [...new Set(worstPeople.flatMap((p) => p.languages))].slice(0, 20)
}

export function board(state: State, q: URLSearchParams): Leaderboard {
  const find = (q.get('q') ?? '').toLowerCase()
  const slug = q.get('language') ?? ''
  const all = people[state].filter((p) => p.total_seconds > 0)
  const found = all.filter((p) => `${p.username} ${p.display_name ?? ''}`.toLowerCase().includes(find))
  const pages = Math.max(1, Math.ceil(found.length / PAGE))
  const page = Math.min(pages, Math.max(1, Number(q.get('page')) || 1))
  const data = found.slice((page - 1) * PAGE, page * PAGE)
  return {
    days: q.get('days') === '30' ? 30 : 7,
    data,
    you: page > 1 ? all.find((p) => p.you) : undefined,
    people: all.length,
    matches: found.length,
    page,
    pages,
    countries: countriesOf(state),
    languages: languagesOf(state),
    language: slug && (languagesOf(state).find((l) => boardSlug(l) === slug) ?? slug),
    pending: state === 'worst',
  }
}

const group = (slug: string, name: string, description: string, member_count: number, hidden = false): Group => ({
  slug,
  name,
  description,
  private: hidden,
  created_at: 1_760_000_000,
  member_count,
})

/** Names have 2 to 50 characters and descriptions up to 200. */
const worstGroups = [
  group(
    'internationalization-localization',
    'Internationalization & Localization Working Group!',
    'https://example.com/workspaces/acme/projects/q3-launch/docs/9f8e7d6c5b4a?tab=comments&filter=unresolved and everything else we could not fit anywhere else, so please read all of it before you ask to join us.',
    200,
  ),
  group('benachrichtigung', 'Benachrichtigungseinstellungsverwaltungsabteilung1', '', 1, true),
  group('go', 'Go', '', 1),
  group('arabic', 'مطورو البرمجيات في العالم العربي', 'نلتقي كل أسبوع ونقارن وقت البرمجة.', 12),
  group('tokyo', '東京ソフトウェア開発者勉強会コミュニティ', '毎週集まってコードを書きます。', 48),
  group('emoji', '🚀🔥✨🦊🌈🎉💯🙌 A 🚀🔥✨🦊🌈🎉💯🙌', '👩🏽‍💻👨‍👩‍👧‍👦🏴󠁧󠁢󠁳󠁣󠁴󠁿', 3),
  group('markup', '<b>Bold</b> &amp; **stars**', '<script>alert(1)</script>', 2),
]

export function groups(state: State, find: string): { mine: Group[]; public: Group[] } {
  const f = (g: Group) => g.name.toLowerCase().includes(find.toLowerCase())
  if (state === 'empty') return { mine: [], public: [] }
  if (state === 'demo' || state === 'one') return { mine: [], public: [oneGroup(state, 'nairobi-gophers')].filter(f) }
  const many = Array.from({ length: 50 }, (_, i) => ({ ...worstGroups[i % 7], slug: `group-${i}`, private: false }))
  return { mine: worstGroups.slice(0, 2), public: (state === 'full' ? many : worstGroups.slice(2)).filter(f) }
}

export function oneGroup(state: State, slug: string): Group {
  if (state === 'worst' || state === 'full') return worstGroups.find((g) => g.slug === slug) ?? worstGroups[0]
  const about = 'Everyone in Nairobi who writes Go, for work or for fun.'
  return group(slug, 'Nairobi Gophers', state === 'empty' ? '' : about, state === 'demo' ? 4 : 1)
}

export function groupView(state: State, slug: string, role: GroupView['role']): GroupView {
  const g = oneGroup(state, slug)
  const rows = state === 'full' ? people.full.slice(0, 200) : people[state]
  return {
    group: { ...g, member_count: Math.max(1, rows.length) },
    role,
    days: 7,
    data: rows,
    removed: state === 'worst' ? worstPeople.slice(1, 4).map((p) => p.username) : [],
    can_delete: role === 'owner',
    pending: false,
  }
}

const items = (names: string[], top: number): Item[] => {
  const all = names.map((name, i) => ({ name, total_seconds: top / (i + 1), percent: 0 }))
  const sum = all.reduce((t, it) => t + it.total_seconds, 0)
  return all.map((it) => ({ ...it, percent: (it.total_seconds / sum) * 100 }))
}

const steps = (value: number, scale: number, ...targets: number[]) =>
  targets.map((t) => ({ target: t * scale, date: value >= t * scale ? '2026-01-31' : undefined }))
const achievements = (big: boolean, none: boolean): Achievement[] => {
  const hours = none ? 0 : (big ? 12_345 : 60) * HOUR
  const days = none ? 0 : big ? 1284 : 1
  return [
    {
      key: 'hours',
      label: 'Time coded',
      about: 'All the time tracked so far',
      unit: 'seconds',
      value: hours,
      steps: steps(hours, HOUR, 1, 10, 50, 100, 250, 500, 1000, 2500, 5000),
    },
    {
      key: 'streak',
      label: 'Longest streak',
      about: 'Days in a row, allowing for freezes and weekends off',
      unit: 'days',
      value: days,
      steps: steps(days, 1, 3, 7, 14, 30, 60, 100, 365),
    },
  ]
}

export function profile(state: State, username: string, days: number): PublicProfile {
  const big = state === 'worst' || state === 'full'
  const p = worstPeople.find((w) => w.username === username) ?? (big ? worstPeople[0] : demoPeople[0])
  const none = state === 'empty'
  const perDay = none ? 0 : big ? 23.9 * HOUR : 3 * HOUR
  const active = state === 'one' ? 1 : days
  const start = Date.UTC(2026, 11, 23) - (days - 1) * 86_400_000
  const daily = Array.from({ length: days }, (_, i) => ({
    date: new Date(start + i * 86_400_000).toISOString().slice(0, 10),
    total_seconds: i >= days - active ? perDay : 0,
  }))
  const total = perDay * active
  const names = big ? languagesOf('worst') : none ? [] : ['Go', 'SQL']
  return {
    username,
    display_name: none ? undefined : p.display_name,
    bio: big
      ? 'I maintain https://example.com/workspaces/acme/projects/q3-launch/docs/9f8e7d6c5b4a?tab=comments&filter=unresolved 👩🏽‍💻 and write about it, نكتب الكود معًا, every day.'
      : none
        ? undefined
        : 'Backend developer in Nairobi.',
    country: none ? undefined : p.country,
    hireable: big,
    avatar: big ? 404 : undefined,
    level: { level: big ? 128 : 1, points: big ? 1_234_567 : 0, from: big ? 1_200_000 : 0, next: big ? 1_300_000 : 60 },
    streak: { current: big ? 1284 : 0, longest: big ? 1284 : 0 },
    achievements: achievements(big, none),
    days,
    start: daily[0].date,
    end: daily[days - 1].date,
    total_seconds: total,
    active_days: none ? 0 : active,
    daily,
    languages: items(names, total / 3),
    editors: items(
      none ? [] : big ? ['Visual Studio Code - Insiders', 'IntelliJ IDEA Ultimate', 'vim'] : ['VS Code'],
      total,
    ),
    projects: big
      ? items(['Q3 Board Deck — FINAL (revised) v12 [approved by legal]', 'a', '東京プロジェクト', 'مشروع'], total)
      : undefined,
  }
}
