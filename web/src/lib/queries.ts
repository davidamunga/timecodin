// Every read the app makes, in one place: the key it is cached under and how
// to fetch it. Components never spell a query key themselves, so a change
// that invalidates one always names the same key the reader used.

import { infiniteQueryOptions, keepPreviousData, queryOptions, skipToken } from '@tanstack/react-query'
import { ApiError, api, type BoardDays, type EventKind } from './api'
import type { BoardView } from './board-search'
import type { Period } from './period'

export const keys = {
  /** Every period of an organization's summaries, or of all of them. */
  summaries: (org?: string) => (org ? ['summaries', org] : ['summaries']),
  /** Every view of a person's public page. */
  public: ['public'],
  /** Every view of the leaderboard. */
  leaderboard: ['leaderboard'],
  /** The lists of groups, and every group's page. */
  groups: ['groups'],
  /** Every project page. */
  project: ['project'],
}

/** Everything that changes when recorded time is renamed, hidden or added. */
export const timeKeys = [
  ['rules'],
  ['entries'],
  ['insights'],
  ['summaries'],
  ['project'],
  ['spend'],
  ['projects'],
  ['public'],
  ['leaderboard'],
  ['groups'],
]

// Who is here
export const meQuery = queryOptions({ queryKey: ['me'], queryFn: api.me, staleTime: 5 * 60_000 })
/** The same for pages that visitors open too: null when nobody is signed in,
 * remembered for a moment so that not every step asks again. */
export const hereQuery = queryOptions({
  queryKey: ['here'],
  queryFn: async ({ client }) => {
    try {
      return await client.ensureQueryData(meQuery)
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) return null
      throw err
    }
  },
  staleTime: 30_000,
})
export const orgsQuery = queryOptions({ queryKey: ['orgs'], queryFn: api.orgs })
export const configQuery = queryOptions({ queryKey: ['config'], queryFn: api.config })
export const setupQuery = queryOptions({ queryKey: ['setup'], queryFn: api.setup })

// Time
export const summariesQuery = (org: string, p: Period) =>
  queryOptions({ queryKey: ['summaries', org, p.start, p.end], queryFn: () => api.orgSummaries(org, p.start, p.end) })
export const insightsQuery = queryOptions({
  queryKey: ['insights'],
  queryFn: api.insights,
  refetchInterval: 60_000,
  staleTime: 30_000,
})
export const projectQuery = (org: string, project: string, p: Period) =>
  queryOptions({
    queryKey: ['project', org, project, p.start, p.end],
    queryFn: () => api.orgProject(org, project, p.start, p.end),
    placeholderData: keepPreviousData,
  })
/** Coding agents: the organization's when named, otherwise your own. */
export const agentsQuery = (org: string | null, p: Period) =>
  queryOptions({
    queryKey: org ? ['agents', org, p.start, p.end] : ['agents', p.start, p.end],
    queryFn: () => (org ? api.orgAgents(org, p.start, p.end) : api.agents(p.start, p.end)),
    placeholderData: keepPreviousData,
  })
/** What an organization's coding agents cost, to show beside its time. */
export const spendQuery = (org: string, p: Period) =>
  queryOptions({
    queryKey: ['spend', org, p.start, p.end],
    queryFn: () => api.spend(org, p.start, p.end),
    placeholderData: keepPreviousData,
  })
export const publicProfileQuery = (username: string, days: number) =>
  queryOptions({
    queryKey: ['public', username, days],
    queryFn: () => api.publicProfile(username, days),
    placeholderData: keepPreviousData,
    retry: false,
  })

// People outside your organizations. While the server is still adding up
// someone's time, ask again.
const whilePending = {
  refetchInterval: (q: { state: { data?: { pending: boolean } } }) => (q.state.data?.pending ? 3000 : false),
} as const
export const leaderboardQuery = ({ days = 7, country = '', language = '', q = '', page = 1 }: BoardView) =>
  queryOptions({
    queryKey: ['leaderboard', days, country, language, q, page],
    queryFn: () => api.leaderboard({ days, country, language, q, page }),
    placeholderData: keepPreviousData,
    ...whilePending,
  })
export const groupsQuery = (search: string) =>
  queryOptions({
    queryKey: ['groups', 'list', search],
    queryFn: () => api.groups(search),
    placeholderData: keepPreviousData,
  })
export const groupQuery = (slug: string, days: BoardDays) =>
  queryOptions({
    queryKey: ['groups', 'one', slug, days],
    queryFn: () => api.group(slug, days),
    // Another period of the same group may stay up meanwhile; another group may not.
    placeholderData: (prev) => (prev?.group.slug === slug ? prev : undefined),
    ...whilePending,
  })
export const groupInviteQuery = (token: string) =>
  queryOptions({ queryKey: ['group-invite', token], queryFn: () => api.peekGroupInvite(token), retry: false })

// Links and codes, checked once and not kept
export const deviceQuery = (code: string) =>
  queryOptions({
    queryKey: ['device', code],
    queryFn: () => api.device(code),
    enabled: !!code,
    retry: false,
    staleTime: Infinity,
    gcTime: 0,
  })
export const resetQuery = (token?: string | null) =>
  queryOptions({
    queryKey: ['reset', token],
    queryFn: token ? () => api.peekReset(token) : skipToken,
    enabled: !!token,
    retry: false,
    staleTime: Infinity,
    gcTime: 0,
  })

// Your account
export const accountQuery = queryOptions({ queryKey: ['account'], queryFn: api.account })
export const prefsQuery = queryOptions({ queryKey: ['prefs'], queryFn: api.prefs })
export const projectNamesQuery = queryOptions({ queryKey: ['projects'], queryFn: api.projects })
export const rulesQuery = queryOptions({ queryKey: ['rules'], queryFn: api.rules })
export const entriesQuery = queryOptions({ queryKey: ['entries'], queryFn: api.entries })
export const computersQuery = queryOptions({ queryKey: ['computers'], queryFn: api.computers })
export const tokensQuery = queryOptions({ queryKey: ['tokens'], queryFn: api.tokens })
export const profileQuery = queryOptions({ queryKey: ['profile'], queryFn: api.profile })
export const forwardQuery = queryOptions({ queryKey: ['forward'], queryFn: api.forward, refetchInterval: 15_000 })
export const dataStatsQuery = queryOptions({ queryKey: ['data-stats'], queryFn: api.dataStats })
export const twoFactorQuery = queryOptions({ queryKey: ['2fa'], queryFn: api.twoFactor })
export const passkeysQuery = queryOptions({ queryKey: ['passkeys'], queryFn: api.passkeys })
export const identitiesQuery = queryOptions({ queryKey: ['identities'], queryFn: api.identities })
export const sessionsQuery = queryOptions({ queryKey: ['sessions'], queryFn: api.sessions })
export const joinRequestsQuery = queryOptions({ queryKey: ['join-requests'], queryFn: api.myRequests })

// Organizations
export const membersQuery = (org: string) =>
  queryOptions({ queryKey: ['members', org], queryFn: () => api.members(org) })
export const membershipQuery = (org: string) =>
  queryOptions({ queryKey: ['membership', org], queryFn: () => api.membership(org) })
export const orgRequestsQuery = (org: string) =>
  queryOptions({ queryKey: ['org-requests', org], queryFn: () => api.orgRequests(org) })
export const invitesQuery = (org: string) =>
  queryOptions({ queryKey: ['invites', org], queryFn: () => api.invites(org) })
export const inviteQuery = (token: string) =>
  queryOptions({ queryKey: ['invite', token], queryFn: () => api.peekInvite(token), retry: false })
export const teamQuery = (org: string, team: string) =>
  queryOptions({ queryKey: ['team', org, team], queryFn: () => api.team(org, team) })
export const auditQuery = (org: string) =>
  infiniteQueryOptions({
    queryKey: ['audit', org],
    queryFn: ({ pageParam }) => api.audit(org, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last) => (last.more ? last.data[last.data.length - 1]?.id : undefined),
  })

// The server
export const adminQuery = queryOptions({ queryKey: ['admin'], queryFn: api.admin })
export const healthQuery = queryOptions({ queryKey: ['admin', 'health'], queryFn: api.serverHealth })
export const serverEventsQuery = (kind: EventKind) =>
  infiniteQueryOptions({
    queryKey: ['admin', 'events', kind],
    queryFn: ({ pageParam }) => api.serverEvents(kind, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last) => (last.more ? last.data[last.data.length - 1]?.id : undefined),
  })
export const accountEventsQuery = infiniteQueryOptions({
  queryKey: ['account-events'],
  queryFn: ({ pageParam }) => api.accountEvents(pageParam),
  initialPageParam: 0,
  getNextPageParam: (last) => (last.more ? last.data[last.data.length - 1]?.id : undefined),
})

// Read by the collections in lib/collections, which also write to them
export const foldersQuery = (org: string) =>
  queryOptions({ queryKey: ['folders', org], queryFn: () => api.folders(org) })
export const teamsQuery = (org: string) => queryOptions({ queryKey: ['teams', org], queryFn: () => api.teams(org) })
