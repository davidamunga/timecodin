import { board, groups, groupView, oneGroup, profile, STATES, type State } from './sample-data'

// Shows the public pages with made-up data, to see whether they hold up:
// open one with ?data=worst while `vite dev` runs. A bar at the bottom changes
// the data. It answers the app's own requests, so no server is needed, and
// none of this is part of a build.

const LABELS: Record<State, string> = {
  demo: 'Demo data',
  worst: 'Worst case',
  empty: 'Empty',
  one: 'One',
  full: '1,284 people',
}
const VIEWS = { visitor: 'Visitor', member: 'Signed in' } as const
type View = keyof typeof VIEWS

const KEY = 'timecodin.sample'
const params = new URLSearchParams(window.location.search)
const [savedState, savedView] = (sessionStorage.getItem(KEY) ?? '').split(' ')
const state = STATES.find((s) => s === (params.get('data') ?? savedState))
const view: View = (params.get('as') ?? savedView) === 'member' ? 'member' : 'visitor'

const me = 'christopher-alexander-montgomery'
const org = { id: 1, slug: me, name: me, personal: true, settings: {}, created_at: 1_760_000_000 }

/** What the server would say, or a status without an answer. */
function answer(state: State, url: URL): unknown {
  const { pathname: path, searchParams: q } = url
  const last = decodeURIComponent(path.slice(path.lastIndexOf('/') + 1))
  if (path === '/api/public/leaderboard') return board(state, q)
  if (path.startsWith('/api/public/groups/')) return oneGroup(state, last)
  if (path.startsWith('/api/public/users/')) return profile(state, last, Number(q.get('days')) || 30)
  if (path === '/api/auth/config')
    return { signup: true, providers: [], key_sign_in: true, email: true, passkeys: true, version: '0.0.0' }
  if (view === 'visitor') return 401
  if (path === '/api/auth/me') return { username: me, signup: true, timezone: 'UTC' }
  if (path === '/api/orgs') return { data: [{ ...org, role: 'owner', member_count: 1 }] }
  if (path === `/api/orgs/${me}`) return { org, role: 'owner' }
  if (path === '/api/account/setup') return { computers: 1, activity: true, releases: '' }
  if (path === '/api/account/profile')
    return { public: true, leaderboard: true, country: 'GS', display_name: '', bio: '' }
  if (path === '/api/groups') return groups(state, q.get('q') ?? '')
  if (path.startsWith('/api/groups/')) return groupView(state, last, 'owner')
  return { data: [] }
}

function show(state: State) {
  const real = window.fetch
  window.fetch = async (input, init) => {
    const url = new URL(input instanceof Request ? input.url : input, window.location.href)
    if (!url.pathname.startsWith('/api/')) return real(input, init)
    const said = answer(state, url)
    return typeof said === 'number' ? Response.json({ error: 'sign in first' }, { status: said }) : Response.json(said)
  }
  sessionStorage.setItem(KEY, `${state} ${view}`)
  if (document.readyState === 'complete') addBar(state)
  else window.addEventListener('load', () => addBar(state))
}

function addBar(state: State) {
  const bar = document.createElement('div')
  bar.id = 'sample-switch'
  bar.style.cssText =
    'position:fixed;bottom:12px;left:50%;translate:-50%;z-index:9999;display:flex;gap:2px;padding:3px;border-radius:9px;background:#ddd;font:12px/1 system-ui;max-width:calc(100vw - 16px);overflow-x:auto'
  const add = (label: string, on: boolean, change: Record<string, string>) => {
    const b = document.createElement('button')
    b.type = 'button'
    b.textContent = label
    b.setAttribute('aria-pressed', String(on))
    b.style.cssText = `padding:6px 9px;border:0;border-radius:7px;white-space:nowrap;color:#222;cursor:pointer;background:${on ? '#fff' : 'none'}`
    b.onclick = () => {
      const url = new URL(window.location.href)
      for (const [k, v] of Object.entries(change)) url.searchParams.set(k, v)
      window.location.href = url.href
    }
    bar.append(b)
  }
  for (const s of STATES) add(LABELS[s], s === state, { data: s })
  for (const v of ['visitor', 'member'] as const) add(VIEWS[v], v === view, { as: v, data: state })
  document.documentElement.append(bar)
}

if (state) show(state)
