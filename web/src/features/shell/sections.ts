import type { OrgListItem } from '../../lib/api'

export type Section = { key: string; label: string; to: string; keys: string; personal: boolean }

const SECTIONS: Section[] = [
  { key: 'overview', label: 'Overview', to: '/o/$org', keys: 'G O', personal: true },
  { key: 'progress', label: 'Progress', to: '/o/$org/progress', keys: 'G P', personal: true },
  { key: 'agents', label: 'Agents', to: '/o/$org/agents', keys: 'G I', personal: true },
  { key: 'folders', label: 'Folders', to: '/o/$org/folders', keys: 'G F', personal: true },
  { key: 'leaderboard', label: 'Leaderboard', to: '/o/$org/leaderboard', keys: 'G L', personal: true },
  { key: 'groups', label: 'Groups', to: '/o/$org/groups', keys: 'G R', personal: true },
  { key: 'teams', label: 'Teams', to: '/o/$org/teams', keys: 'G T', personal: false },
  { key: 'members', label: 'Members', to: '/o/$org/members', keys: 'G M', personal: false },
  { key: 'settings', label: 'Settings', to: '/o/$org/settings', keys: 'G S', personal: true },
]

/** Reached from the username in the top bar and the palette, not the tabs. */
export const ACCOUNT: Section = { key: 'account', label: 'Account', to: '/o/$org/account', keys: 'G A', personal: true }

/** The pages this organization has. Personal workspaces have no people. */
export const sectionsFor = (org: OrgListItem) => SECTIONS.filter((s) => s.personal || !org.personal)
