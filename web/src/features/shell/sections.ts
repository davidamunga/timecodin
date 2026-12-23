import type { OrgListItem } from '../../lib/api'

export type Section = {
  key: string
  label: string
  to: string
  search?: { mine: true }
  keys: string
  personal: boolean
}

const SECTIONS: Section[] = [
  { key: 'overview', label: 'Overview', to: '/o/$org', keys: 'G O', personal: true },
  { key: 'progress', label: 'Progress', to: '/o/$org/progress', keys: 'G P', personal: true },
  { key: 'agents', label: 'Agents', to: '/o/$org/agents', keys: 'G I', personal: true },
  { key: 'folders', label: 'Folders', to: '/o/$org/folders', keys: 'G F', personal: true },
  // From here it opens on the person's own country.
  { key: 'leaderboard', label: 'Leaderboard', to: '/leaderboard', search: { mine: true }, keys: 'G L', personal: true },
  { key: 'groups', label: 'Groups', to: '/groups', keys: 'G R', personal: true },
  { key: 'teams', label: 'Teams', to: '/o/$org/teams', keys: 'G T', personal: false },
  { key: 'members', label: 'Members', to: '/o/$org/members', keys: 'G M', personal: false },
  { key: 'settings', label: 'Settings', to: '/o/$org/settings', keys: 'G S', personal: true },
]

/** Reached from the username in the top bar and the palette, not the tabs. */
const ACCOUNT: Section = { key: 'account', label: 'Account', to: '/o/$org/account', keys: 'G A', personal: true }

/** How the server is doing, for the people who run it. */
const SERVER: Section = { key: 'server', label: 'Server', to: '/o/$org/admin', keys: 'G V', personal: true }

/** The pages this organization has. Personal workspaces have no people. */
export const sectionsFor = (org: OrgListItem) => SECTIONS.filter((s) => s.personal || !org.personal)

/** Every page this person can jump to, with those that aren't tabs. */
export const placesFor = (org: OrgListItem, admin?: boolean) => [
  ...sectionsFor(org),
  ACCOUNT,
  ...(admin ? [SERVER] : []),
]
