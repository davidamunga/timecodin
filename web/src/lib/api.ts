// Client for the TimeCodin API. Authentication is the HttpOnly session cookie, so
// no token ever lives in JavaScript.

import type { BoardView } from './board-search'

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}

/** Shows the "confirm it's you" dialog and resolves true once the person has
 * confirmed, false if they cancel. Set by <ConfirmGate/>. */
let confirmIdentity: (() => Promise<boolean>) | null = null
export function setConfirmHandler(fn: typeof confirmIdentity) {
  confirmIdentity = fn
}

/** Asks for a confirmation now, before something the browser will navigate
 * to (such as connecting GitHub). Resolves true when confirmed. */
export const confirmFirst = () => (confirmIdentity ? confirmIdentity() : Promise.resolve(false))

async function request<T>(
  path: string,
  init?: { method?: string; json?: unknown; file?: Blob },
  retried = false,
): Promise<T> {
  const headers: Record<string, string> = {}
  let body: string | Blob | undefined = init?.file
  if (init?.json !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(init.json)
  }
  const res = await fetch(path, { method: init?.method, headers, body, credentials: 'same-origin' })
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => ({}))
  // Risky changes need a recent confirmation: ask, then try once more.
  if (res.status === 403 && data.confirm === true && !retried && confirmIdentity) {
    if (await confirmIdentity()) return request<T>(path, init, true)
  }
  if (!res.ok) throw new ApiError(res.status, data.error ?? res.statusText)
  return data as T
}

const send = <T = void>(method: string, path: string, json?: unknown) => request<T>(path, { method, json: json ?? {} })

// ---- types ----

export type Ceremony<Options> = { ceremony: string; options: { publicKey: Options } }
export type Passkey = { id: number; name: string; created: number; last_used?: number }
export type SessionInfo = {
  id: string
  created?: number
  last_seen?: number
  ip?: string
  agent?: string
  current: boolean
}

export type Item = {
  name: string
  total_seconds: number
  percent: number
  /** Machines only: the operating system. */
  system?: string
}

export type DaySummary = {
  date: string
  total_seconds: number
  projects: Item[]
  languages: Item[]
  editors: Item[]
  operating_systems: Item[]
  categories: Item[]
  machines: Item[]
}

export type MemberTotal = {
  username: string
  total_seconds: number
  top_language: string
  active_days: number
  avatar?: number
  focus_sessions?: number
  move?: number
  new?: boolean
  hidden?: boolean
}

export type Summaries = {
  data: DaySummary[]
  start: string
  end: string
  timezone: string
  cumulative_total: { seconds: number; text: string; digital: string }
  daily_average_secs: number
  members: MemberTotal[]
  scope: 'all' | 'self'
  lines?: Lines
}

/** Line changes editors report, split by who made them. */
export type Lines = {
  ai: number
  human: number
  days: { date: string; ai: number; human: number }[]
  projects: { name: string; ai: number; human: number }[]
}

export type FileNode = { name: string; path: string; seconds: number; children?: FileNode[]; rest?: number }

export type BranchLife = { name: string; first: number; last: number; seconds: number; days: Record<string, number> }

/** What one branch took: your time, your agents' time and what they cost. */
export type BranchWork = {
  name: string
  you_seconds: number
  agent_seconds: number
  turns: number
  cost: number
  unpriced_tokens: number
}

export type ProjectSummary = Omit<Summaries, 'members' | 'scope' | 'lines'> & {
  tree?: FileNode
  project: string
  branches: Item[]
  branch_lives?: BranchLife[]
  /** Empty when no agent worked on the project. */
  branch_work?: BranchWork[]
  files: Item[]
  files_hidden: boolean
  members: MemberTotal[]
  scope: 'all' | 'self'
}

export type Computer = { id: number; name: string; hint: string; created: number; last_used?: number }
export type DeviceLogin = { user_code: string; name: string; ip: string; created_at: number; expires_at: number }
export type AccountEmail = { email: string; verified_at?: number; pending?: string; pending_at?: number }
export type Invite = {
  id: number
  role: Role
  created_by: string
  created_at: number
  expires_at: number
  max_uses: number
  uses: number
}

/** Where someone stands, and the points this level and the next start at. */
export type Level = { level: number; points: number; from: number; next: number }
export type Achievement = {
  key: string
  label: string
  about: string
  unit: 'seconds' | 'days' | 'count'
  value: number
  /** Smallest first; reached on date, or not yet without one. */
  steps: { target: number; date?: string }[]
}

/** What someone chose to show others. */
export type Profile = {
  public: boolean
  show_projects: boolean
  display_name: string
  bio: string
  country: string
  leaderboard: boolean
  plain_picture: boolean
  /** Open to work. */
  hireable: boolean
}
/** Your own, whether an admin keeps you off the leaderboard, and whether you
 * uploaded your picture. */
export type OwnProfile = Profile & { off_leaderboard: boolean; own_picture: boolean }

/** One person in a ranking. avatar is the version of their picture, if any. */
export type Ranked = {
  rank: number
  username: string
  display_name?: string
  country?: string
  avatar?: number
  public: boolean
  hireable?: boolean
  total_seconds: number
  active_days: number
  /** The few they used most. */
  languages: string[]
  you?: boolean
  role?: 'owner' | 'member'
}
export type BoardDays = 7 | 30
export type Leaderboard = {
  days: BoardDays
  data: Ranked[]
  /** Your own place, when it is on another page. */
  you?: Ranked
  /** Everyone ranked, whatever was searched for. */
  people: number
  matches: number
  page: number
  pages: number
  countries: { code: string; people: number; total_seconds: number }[]
  languages: string[]
  /** The name of the language asked for; empty when there is no such one. */
  language: string
  /** Some people's time is still being added up. */
  pending: boolean
}

export type Group = {
  slug: string
  name: string
  description: string
  private: boolean
  created_at: number
  member_count: number
}
export type GroupView = {
  group: Group
  role: 'owner' | 'member' | 'removed' | ''
  days: BoardDays
  data: Ranked[]
  removed?: string[]
  can_delete: boolean
  pending: boolean
}

export type PublicProfile = {
  username: string
  display_name?: string
  bio?: string
  country?: string
  hireable?: boolean
  avatar?: number
  level?: Level
  streak?: { current: number; longest: number }
  achievements?: Achievement[]
  days: number
  start: string
  end: string
  total_seconds: number
  active_days: number
  daily: { date: string; total_seconds: number }[]
  languages: Item[]
  editors: Item[]
  projects?: Item[]
}

export type Segment = { start: number; end: number; project: string; manual?: boolean }
export type ApiToken = { id: number; name: string; hint: string; created: number; last_used?: number }

export type Provider = { id: string; name: string }
export type Identity = { provider: string; email: string; login: string; created_at: number }
export type RuleKind = 'rename' | 'ignore_project' | 'ignore_path'
export type Rule = { id: number; kind: RuleKind; match: string; target?: string }
export type RulesView = { rules: Rule[]; projects: { name: string; shown: string; hidden: boolean }[] }
export type ManualEntry = {
  id: number
  start: number
  duration: number
  project: string
  note: string
  created_at: number
}
export type DayTimeline = {
  date: string
  seconds: number
  segments: Segment[]
  focus: number
  switches: number
  switches_per_hour: number
  calm: boolean
}
export type InsightRecord = {
  key: string
  label: string
  value: number
  unit: 'seconds' | 'days' | 'count'
  date: string
  note?: string
  new: boolean
}
export type Progress = { key: string; label: string; value: number; target: number; unit: 'seconds' | 'days' | 'count' }
export type Insights = {
  today: DayTimeline
  week: DayTimeline[]
  goal: {
    target: number
    done: number
    expect: number
    days: { date: string; seconds: number }[]
    week_of: string
    last_week: number
    reached: boolean
  }
  streak: {
    current: number
    longest: number
    freezes: number
    frozen: string[]
    today_done: boolean
    next_freeze_in: number
    threshold: number
    weekends_off: boolean
  }
  focus: { today: number; week: number; last_week: number; longest: number; min_seconds: number }
  records: InsightRecord[]
  rhythm: { hours: number[]; peak: number; label: string; days: number }
  project_goals: { project: string; target: number; done: number; last_week: number; reached: boolean }[]
  calm: { week: number; last_week: number }
  level: Level
  achievements: Achievement[]
  milestones: { earned: { key: string; label: string; date: string }[]; next: Progress[] }
}
export type Prefs = {
  weekly_goal_minutes: number
  weekends_off: boolean
  timezone: string
  digest_enabled: boolean
  digest_host: string
  goal_alerts: boolean
  project_goals: Record<string, number>
}
export type PrefsChange = Partial<Omit<Prefs, 'digest_host' | 'project_goals'>> & {
  digest_url?: string
  project_goal?: { project: string; weekly_minutes: number }
}

export type Role = 'owner' | 'admin' | 'member'

export type OrgSettings = {
  timeout_minutes: number
  hide_file_names: boolean
  member_stats: 'everyone' | 'admins'
  admins_need_2fa?: boolean
}

export type Org = {
  id: number
  slug: string
  name: string
  personal: boolean
  settings: OrgSettings
  created_at: number
}
export type OrgListItem = Org & { role: Role; member_count: number }
export type Member = { username: string; role: Role; joined_at: number; avatar?: number }

/** An organization asking someone, by username, to join. */
export type JoinRequest = {
  org: string
  org_name: string
  username: string
  role: Role
  invited_by: string
  created_at: number
}

export type Team = {
  id: number
  slug: string
  name: string
  description: string
  visibility: 'org' | 'private'
  member_count: number
  created_at: number
}
export type TeamMember = { username: string; role: 'lead' | 'member'; avatar?: number }

export type FolderColor = 'vermilion' | 'ink' | 'ochre' | 'moss' | 'plum' | 'slate'
export const FOLDER_COLORS: FolderColor[] = ['vermilion', 'ochre', 'moss', 'ink', 'plum', 'slate']
export type Folder = { id: number; parent_id: number | null; name: string; color: FolderColor; projects: string[] }

export type Me = {
  username: string
  signup: boolean
  demo?: boolean
  admin?: boolean
  update?: string
  avatar?: number
  /** The zone saved for emails, editors and their public page. */
  timezone?: string
  /** An admin who has to turn on two-step sign-in before the Server page opens. */
  needs_two_factor?: boolean
}

export type AuditEntry = {
  id: number
  actor: string
  action: string
  target?: string
  detail?: string
  created_at: number
}

export type ServerEvent = {
  id: number
  kind: 'admin' | 'security' | 'server' | 'own'
  actor?: string
  action: string
  target?: string
  detail?: string
  ip?: string
  created_at: number
}
export type EventKind = 'all' | 'admin' | 'security' | 'server'
type EventPage = { data: ServerEvent[]; more: boolean }
export type AdminUser = {
  id: number
  username: string
  heartbeats: number
  first_seen?: number
  last_seen?: number
  two_factor: boolean
  has_password: boolean
  admin: boolean
  demo: boolean
  you: boolean
  off_leaderboard: boolean
  suspended: boolean
}
export type ServerProblem =
  'disk_low' | 'database_big' | 'backup_none' | 'backup_old' | 'mail_failed' | 'mail_waiting' | 'guessing' | 'one_step'
export type ServerHealth = {
  problems: ServerProblem[]
  started_at: number
  database: number
  /** 0 when there is none, like the one for emails. */
  database_limit: number
  disk: { free: number; total: number } | null
  /** Whether the server can tell when it was last backed up. */
  backups: boolean
  last_backup: number
  mail: { waiting: number; failed: number; sent: number; limit: number } | null
  guessed: number
}
export type AdminView = {
  users: AdminUser[]
  heartbeats: number
  disk_bytes: number
  signup: boolean
  signup_flag: boolean
  front_page: boolean
  admin_two_factor: boolean
  admins_flag: boolean
  version: string
  update: { tag: string; page: string; notes: string } | null
  update_check: boolean
  update_command: string
}
export type Forward = {
  url: string
  enabled: boolean
  sent: number
  last_ok: number
  last_error: string
  created_at: number
  key_hint: string
}
export type DemoAccount = { username: string; password: string; org: string }

// ---- endpoints ----

const group = (slug: string) => `/api/groups/${encodeURIComponent(slug)}`

const org = (slug: string) => `/api/orgs/${encodeURIComponent(slug)}`

/** The browser's timezone: days and weeks are the viewer's own. */
export const TZ = Intl.DateTimeFormat().resolvedOptions().timeZone

/** What coding agents cost in dollars, at list API prices unless they say. */
export type Spend = {
  total: number
  unpriced_tokens: number
  days: { date: string; cost: number }[]
  projects: Record<string, number>
}
export type AgentTurn = {
  agent: string
  project: string
  branch?: string
  start: number
  seconds: number
  tools: number
  tokens: number
  cost: number
  model?: string
  open?: boolean
}
export type AgentGroup = {
  name: string
  agent_seconds: number
  you_seconds?: number
  turns: number
  tools: number
  tokens: number
  cost: number
}
export type AgentModel = {
  name: string
  input: number
  output: number
  cache_write: number
  cache_read: number
  cost: number
  priced: boolean
}
export type AgentReport = {
  start: string
  end: string
  totals: {
    agent_seconds: number
    session_seconds: number
    alongside_seconds: number
    you_seconds: number
    turns: number
    tools: number
    tokens: number
    cost: number
    unpriced_tokens: number
    longest_turn: number
  }
  days: {
    date: string
    agent_seconds: number
    alongside_seconds: number
    you_seconds: number
    turns: number
    tokens: number
    cost: number
  }[]
  hours: number[]
  projects: AgentGroup[]
  agents: AgentGroup[]
  models: AgentModel[]
  live: AgentTurn[]
  recent: AgentTurn[]
  /** Team view only: who is visible, alphabetically. */
  members?: {
    username: string
    agent_seconds: number
    alongside_seconds: number
    you_seconds: number
    turns: number
    tokens: number
    cost: number
    hidden?: boolean
  }[]
  scope?: 'all' | 'self'
}

export const api = {
  // auth
  me: () => request<Me>('/api/auth/me'),
  config: () =>
    request<{
      signup: boolean
      front_page: boolean
      demo?: DemoAccount
      providers: Provider[]
      key_sign_in: boolean
      email: boolean
      passkeys: boolean
      source?: string
      version?: string
    }>('/api/auth/config'),
  confirmStatus: () =>
    request<{ fresh: boolean; password: boolean; two_factor: boolean; passkey: boolean; providers: Provider[] }>(
      '/api/auth/confirm',
    ),
  confirm: (proof: { password?: string; code?: string }) => send('POST', '/api/auth/confirm', proof),
  identities: () => request<{ data: Identity[]; providers: Provider[] }>('/api/account/identities'),
  unlinkIdentity: (provider: string) => send('DELETE', `/api/account/identities/${encodeURIComponent(provider)}`),
  login: (body: { username?: string; password?: string; api_key?: string }) =>
    send<{ username?: string; two_factor?: boolean; challenge?: string }>('POST', '/api/auth/login', body),
  completeTwoFactor: (challenge: string, code: string) =>
    send<{ username: string }>('POST', '/api/auth/2fa', { challenge, code }),
  audit: (org: string, before?: number) =>
    request<{ data: AuditEntry[]; more: boolean }>(`/api/orgs/${org}/audit${before ? `?before=${before}` : ''}`),
  admin: () => request<AdminView>('/api/admin'),
  setSignup: (signup: boolean) => send<{ signup: boolean }>('PATCH', '/api/admin/settings', { signup }),
  setFrontPage: (on: boolean) => send<{ front_page: boolean }>('PATCH', '/api/admin/settings', { front_page: on }),
  setAdminTwoFactor: (on: boolean) =>
    send<{ admin_two_factor: boolean }>('PATCH', '/api/admin/settings', { admin_two_factor: on }),
  serverEvents: (kind: EventKind, before: number) =>
    request<EventPage>(`/api/admin/events?before=${before}${kind === 'all' ? '' : `&kind=${kind}`}`),
  accountEvents: (before: number) => request<EventPage>(`/api/account/events?before=${before}`),
  adminResetPassword: (id: number) => send<{ password: string }>('POST', `/api/admin/users/${id}/password`),
  adminResetTwoFactor: (id: number) => send('DELETE', `/api/admin/users/${id}/2fa`),
  adminLeaderboard: (id: number, off: boolean) => send('PUT', `/api/admin/users/${id}/leaderboard`, { off }),
  serverHealth: () => request<ServerHealth>('/api/admin/health'),
  adminSuspend: (id: number, suspended: boolean) => send('PUT', `/api/admin/users/${id}/suspended`, { suspended }),
  adminDeleteUser: (id: number, confirm: string) => send('DELETE', `/api/admin/users/${id}`, { confirm }),
  tokens: () => request<{ data: ApiToken[] }>('/api/account/tokens').then((r) => r.data),
  createToken: (name: string) => send<{ token: string; data: ApiToken }>('POST', '/api/account/tokens', { name }),
  deleteToken: (id: number) => send('DELETE', `/api/account/tokens/${id}`),
  setup: () => request<{ computers: number; activity: boolean; releases: string }>('/api/account/setup'),
  computers: () => request<{ data: Computer[] }>('/api/account/computers').then((r) => r.data),
  deleteComputer: (id: number) => send('DELETE', `/api/account/computers/${id}`),
  device: (code: string) => request<DeviceLogin>(`/api/device?code=${encodeURIComponent(code)}`),
  decideDevice: (code: string, allow: boolean) =>
    send<{ allowed: boolean; name: string }>('POST', '/api/device/approve', { code, allow }),
  twoFactor: () => request<{ enabled: boolean; recovery_left: number }>('/api/account/2fa'),
  setupTwoFactor: (password: string) =>
    send<{ secret: string; url: string; qr_svg: string }>('POST', '/api/account/2fa/setup', { password }),
  enableTwoFactor: (code: string) => send<{ recovery_codes: string[] }>('POST', '/api/account/2fa/enable', { code }),
  disableTwoFactor: (code: string) => send('POST', '/api/account/2fa/disable', { code }),
  newRecoveryCodes: (code: string) => send<{ recovery_codes: string[] }>('POST', '/api/account/2fa/recovery', { code }),
  register: (body: { username: string; password: string }) =>
    send<{ username: string; api_key: string }>('POST', '/api/auth/register', body),
  firstVisit: (token: string) => send<{ username?: string; challenge?: string }>('POST', '/api/auth/start', { token }),
  logout: () => send('POST', '/api/auth/logout'),
  // account
  account: () =>
    request<{
      username: string
      has_password: boolean
      email: AccountEmail
      can_email: boolean
      weekly_report: boolean
      bounced: string
    }>('/api/account'),
  setWeeklyReport: (weekly: boolean) => send<{ weekly: boolean }>('PUT', '/api/account/email/reports', { weekly }),
  sendTestReport: () => send('POST', '/api/account/email/reports/test'),
  retryBounced: () => send('DELETE', '/api/account/email/bounce'),
  unsubscribe: (key: string) => send<{ unsubscribed: boolean }>('POST', '/api/mail/unsubscribe', { key }),
  setEmail: (email: string) => send<AccountEmail>('PUT', '/api/account/email', { email }),
  resendEmail: () => send<AccountEmail>('POST', '/api/account/email/resend'),
  deleteEmail: () => send('DELETE', '/api/account/email'),
  verifyEmail: (token: string) => send<{ email: string }>('POST', '/api/auth/verify', { token }),
  forgotPassword: (login: string) => send('POST', '/api/auth/forgot', { login }),
  peekReset: (token: string) => send<{ username: string }>('POST', '/api/auth/reset/peek', { token }),
  resetPassword: (token: string, password: string) => send('POST', '/api/auth/reset', { token, password }),
  rotateKey: (password: string) => send<{ api_key: string }>('POST', '/api/account/key', { password }),
  changePassword: (current: string, next: string) => send('PUT', '/api/account/password', { current, new: next }),
  revokeSessions: () => send('POST', '/api/account/sessions/revoke'),
  sessions: () => request<{ data: SessionInfo[] }>('/api/account/sessions').then((r) => r.data),
  endSession: (id: string) => send('DELETE', `/api/account/sessions/${encodeURIComponent(id)}`),
  passkeys: () => request<{ data: Passkey[] }>('/api/account/passkeys').then((r) => r.data),
  beginPasskey: () => send<Ceremony<PublicKeyCredentialCreationOptionsJSON>>('POST', '/api/account/passkeys/begin'),
  addPasskey: (ceremony: string, name: string, credential: unknown) =>
    send<{ data: Passkey }>('POST', '/api/account/passkeys', { ceremony, name, credential }),
  deletePasskey: (id: number) => send('DELETE', `/api/account/passkeys/${id}`),
  beginPasskeyLogin: () => send<Ceremony<PublicKeyCredentialRequestOptionsJSON>>('POST', '/api/auth/passkey/begin'),
  passkeyLogin: (ceremony: string, credential: unknown) =>
    send<{ username: string }>('POST', '/api/auth/passkey', { ceremony, credential }),
  beginPasskeyConfirm: () =>
    send<Ceremony<PublicKeyCredentialRequestOptionsJSON>>('POST', '/api/auth/confirm/passkey/begin'),
  passkeyConfirm: (ceremony: string, credential: unknown) =>
    send('POST', '/api/auth/confirm/passkey', { ceremony, credential }),
  deleteAccount: (password: string, confirm: string) => send('DELETE', '/api/account', { password, confirm }),
  forward: () => request<{ forward: Forward | null }>('/api/account/forward'),
  setForward: (body: { url: string; api_key: string; history: boolean }) =>
    send<{ forward: Forward }>('PUT', '/api/account/forward', body),
  toggleForward: (enabled: boolean) => send<{ forward: Forward }>('PATCH', '/api/account/forward', { enabled }),
  deleteForward: () => send('DELETE', '/api/account/forward'),
  profile: () => request<OwnProfile>('/api/account/profile'),
  setProfile: (body: Partial<Profile>) => send<OwnProfile>('PUT', '/api/account/profile', body),
  setPicture: (file: Blob) => request<void>('/api/account/picture', { method: 'PUT', file }),
  deletePicture: () => send('DELETE', '/api/account/picture'),
  leaderboard: ({ days = 7, country = '', language = '', q: find = '', page = 1 }: BoardView) => {
    const q = new URLSearchParams({ days: String(days), country, language, q: find, page: String(page) })
    return request<Leaderboard>(`/api/public/leaderboard?${q}`)
  },
  groups: (search: string) =>
    request<{ mine: Group[]; public: Group[] }>(`/api/groups?q=${encodeURIComponent(search)}`),
  group: (slug: string, days: BoardDays) => request<GroupView>(`${group(slug)}?days=${days}`),
  createGroup: (body: Pick<Group, 'name' | 'description' | 'private'>) => send<Group>('POST', '/api/groups', body),
  updateGroup: (slug: string, body: Partial<Pick<Group, 'name' | 'description' | 'private'>>) =>
    send<Group>('PATCH', group(slug), body),
  deleteGroup: (slug: string) => send('DELETE', group(slug)),
  joinGroup: (slug: string) => send<Group>('POST', `${group(slug)}/join`),
  leaveGroup: (slug: string) => send('POST', `${group(slug)}/leave`),
  newGroupLink: (slug: string) => send<{ token: string }>('POST', `${group(slug)}/link`),
  removeFromGroup: (slug: string, username: string) => send('DELETE', `${group(slug)}/members/${username}`),
  allowInGroup: (slug: string, username: string) => send('POST', `${group(slug)}/members/${username}/allow`),
  /** A public group, for someone who isn't signed in. */
  peekGroup: (slug: string) => request<Group>(`/api/public/groups/${encodeURIComponent(slug)}`),
  peekGroupInvite: (token: string) => request<Group>(`/api/group-invites/${encodeURIComponent(token)}`),
  acceptGroupInvite: (token: string) => send<Group>('POST', `/api/group-invites/${encodeURIComponent(token)}/accept`),
  publicProfile: (username: string, days: number) => {
    const q = new URLSearchParams({ days: String(days), timezone: Intl.DateTimeFormat().resolvedOptions().timeZone })
    return request<PublicProfile>(`/api/public/users/${encodeURIComponent(username)}?${q}`)
  },
  insights: () => request<Insights>(`/api/insights?timezone=${encodeURIComponent(TZ)}`),
  prefs: () => request<Prefs>('/api/account/prefs'),
  setTimezone: (timezone: string) => send('PUT', '/api/account/timezone', { timezone }),
  setPrefs: (body: PrefsChange) => send<Prefs>('PUT', '/api/account/prefs', body),
  rules: () => request<RulesView>('/api/account/rules'),
  addRule: (r: Omit<Rule, 'id'>) => send<Rule>('POST', '/api/account/rules', r),
  deleteRule: (id: number) => send('DELETE', `/api/account/rules/${id}`),
  entries: () => request<{ data: ManualEntry[] }>('/api/account/entries'),
  addEntry: (e: { start: number; minutes: number; project: string; note: string }) =>
    send<ManualEntry>('POST', '/api/account/entries', e),
  deleteEntry: (id: number) => send('DELETE', `/api/account/entries/${id}`),
  digestTest: () => send<{ sent: boolean }>('POST', '/api/account/prefs/digest-test', {}),
  dataStats: () => request<{ heartbeats: number; first: number; last: number }>('/api/account/data'),
  /** Streams the file straight from disk; the server parses it as it arrives. */
  importData: async (file: File) => {
    const r = await fetch('/api/account/import', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: file,
      credentials: 'same-origin',
    })
    const body = await r.json().catch(() => ({}))
    if (!r.ok) throw new ApiError(r.status, body.error ?? `HTTP ${r.status}`)
    return body as {
      read: number
      stored: number
      skipped: number
      duplicates: number
      invalid: number
      rules?: { added: number; skipped: number }
      manual_entries?: { added: number; skipped: number }
      agent_events?: { added: number; skipped: number }
    }
  },

  // organizations
  orgs: () => request<{ data: OrgListItem[] }>('/api/orgs').then((r) => r.data),
  org: (slug: string) => request<{ org: Org; role: Role }>(org(slug)),
  createOrg: (body: { name: string; slug?: string }) => send<{ org: Org; role: Role }>('POST', '/api/orgs', body),
  updateOrg: (slug: string, body: { name?: string; settings?: OrgSettings }) =>
    send<{ org: Org; role: Role }>('PATCH', org(slug), body),
  deleteOrg: (slug: string) => send('DELETE', org(slug)),
  projects: () => request<{ data: string[] }>('/api/projects').then((r) => r.data),

  // time
  reportUrl: (slug: string, start: string, end: string) =>
    `${org(slug)}/report.csv?${new URLSearchParams({ start, end, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone })}`,
  agents: (start: string, end: string) =>
    request<AgentReport>(`/api/agents?${new URLSearchParams({ start, end, timezone: TZ })}`),
  spend: (slug: string, start: string, end: string) =>
    request<Spend>(`${org(slug)}/spend?${new URLSearchParams({ start, end, timezone: TZ })}`),
  orgAgents: (slug: string, start: string, end: string) =>
    request<AgentReport>(`${org(slug)}/agents?${new URLSearchParams({ start, end, timezone: TZ })}`),
  orgSummaries: (slug: string, start: string, end: string) => {
    const q = new URLSearchParams({ start, end, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone })
    return request<Summaries>(`${org(slug)}/summaries?${q}`)
  },

  orgProject: (slug: string, project: string, start: string, end: string) => {
    const q = new URLSearchParams({ start, end, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone })
    return request<ProjectSummary>(`${org(slug)}/projects/${encodeURIComponent(project)}?${q}`)
  },

  // invites and membership
  invites: (slug: string) => request<{ data: Invite[] }>(`${org(slug)}/invites`).then((r) => r.data),
  createInvite: (slug: string, body: { role: Role; days: number; max_uses: number; email?: string }) =>
    send<{ invite: Invite; token: string; emailed: boolean }>('POST', `${org(slug)}/invites`, body),
  deleteInvite: (slug: string, id: number) => send('DELETE', `${org(slug)}/invites/${id}`),
  peekInvite: (token: string) =>
    request<{
      org?: { name: string; slug: string }
      role: Role
      usable: boolean
      reason?: string
      invited_by: string
      expires_at: number
    }>(`/api/invites/${encodeURIComponent(token)}`),
  acceptInvite: (token: string) =>
    send<{ org: { name: string; slug: string }; joined: boolean }>(
      'POST',
      `/api/invites/${encodeURIComponent(token)}/accept`,
    ),
  membership: (slug: string) => request<{ role: Role; on_leaderboard: boolean }>(`${org(slug)}/me`),
  setMembership: (slug: string, onLeaderboard: boolean) =>
    send<{ role: Role; on_leaderboard: boolean }>('PUT', `${org(slug)}/me`, { on_leaderboard: onLeaderboard }),

  // members
  members: (slug: string) => request<{ data: Member[] }>(`${org(slug)}/members`).then((r) => r.data),
  askMember: (slug: string, username: string, role: Role) => send('POST', `${org(slug)}/members`, { username, role }),
  orgRequests: (slug: string) => request<{ data: JoinRequest[] }>(`${org(slug)}/requests`).then((r) => r.data),
  withdrawRequest: (slug: string, username: string) => send('DELETE', `${org(slug)}/requests/${username}`),
  myRequests: () => request<{ data: JoinRequest[] }>('/api/account/requests').then((r) => r.data),
  acceptRequest: (slug: string) => send('POST', `/api/account/requests/${encodeURIComponent(slug)}/accept`),
  declineRequest: (slug: string) => send('DELETE', `/api/account/requests/${encodeURIComponent(slug)}`),
  setMemberRole: (slug: string, username: string, role: Role) =>
    send('PATCH', `${org(slug)}/members/${username}`, { role }),
  removeMember: (slug: string, username: string) => send('DELETE', `${org(slug)}/members/${username}`),

  // teams
  teams: (slug: string) => request<{ data: Team[] }>(`${org(slug)}/teams`).then((r) => r.data),
  team: (slug: string, team: string) =>
    request<{ team: Team; members: TeamMember[]; can_manage: boolean }>(`${org(slug)}/teams/${team}`),
  createTeam: (slug: string, body: { name: string; description?: string }) =>
    send<{ team: Team }>('POST', `${org(slug)}/teams`, body),
  updateTeam: (slug: string, team: string, body: Partial<Pick<Team, 'name' | 'description' | 'visibility'>>) =>
    send<{ team: Team }>('PATCH', `${org(slug)}/teams/${team}`, body),
  deleteTeam: (slug: string, team: string) => send('DELETE', `${org(slug)}/teams/${team}`),
  addTeamMember: (slug: string, team: string, username: string, role: 'lead' | 'member') =>
    send('POST', `${org(slug)}/teams/${team}/members`, { username, role }),
  removeTeamMember: (slug: string, team: string, username: string) =>
    send('DELETE', `${org(slug)}/teams/${team}/members/${username}`),

  // folders
  folders: (slug: string) => request<{ data: Folder[] }>(`${org(slug)}/folders`).then((r) => r.data),
  createFolder: (slug: string, body: { name: string; color: FolderColor; parent_id?: number | null }) =>
    send<{ folder: Folder }>('POST', `${org(slug)}/folders`, body),
  updateFolder: (slug: string, id: number, body: { name?: string; color?: FolderColor }) =>
    send('PATCH', `${org(slug)}/folders/${id}`, body),
  deleteFolder: (slug: string, id: number) => send('DELETE', `${org(slug)}/folders/${id}`),
  setFolderProjects: (slug: string, id: number, projects: string[]) =>
    send('PUT', `${org(slug)}/folders/${id}/projects`, { projects }),
}
