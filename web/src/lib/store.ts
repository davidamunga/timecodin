// App-level UI state, held in TanStack Store: theme, overlays, and the
// organization the user last worked in. Server data lives in Query / DB.

import { createStore } from '@tanstack/react-store'

export type ThemePref = 'system' | 'light' | 'dark'

const KEYS = { theme: 'timecodin.theme', org: 'timecodin.org', welcomed: 'timecodin.welcomed' } as const

function read(key: string): string | null {
  try {
    return typeof localStorage === 'undefined' ? null : localStorage.getItem(key)
  } catch {
    return null
  }
}

function write(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    /* private mode: preference simply does not persist */
  }
}

/** The last goal or level this browser has shown someone, so news is marked once. */
export const lastSeen = (key: string) => read(`timecodin.seen.${key}`)
export const markSeen = (key: string, value: string) => write(`timecodin.seen.${key}`, value)

export const ui = createStore({
  theme: (read(KEYS.theme) as ThemePref | null) ?? 'system',
  lastOrg: read(KEYS.org) as string | null,
  /** Who has been through, or left, the setup wizard in this browser. */
  welcomed: read(KEYS.welcomed) as string | null,
  /** A new account's API key, shown in the wizard. Only ever in memory. */
  freshKey: null as string | null,
  paletteOpen: false,
  helpOpen: false,
})

/** The page's background, for the bars around it: `--paper` in each theme. */
export const BAR_COLOR = { light: '#ffffff', dark: '#121212' }

const darkQuery = typeof window === 'undefined' ? null : window.matchMedia('(prefers-color-scheme: dark)')

/** BoardUI components switch on a `.dark` class; ours follow color-scheme.
 * Keep the class in step with the theme actually showing. */
function syncDarkClass() {
  const root = document.documentElement
  const pref = root.getAttribute('data-theme')
  root.classList.toggle('dark', pref ? pref === 'dark' : !!darkQuery?.matches)
}

/** The colour a phone gives the bars around the page. The tags follow the
 * phone's own theme; a theme picked here has to win over it. */
export function syncBarColor() {
  const pref = document.documentElement.getAttribute('data-theme')
  for (const tag of document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')) {
    const scheme = tag.content === BAR_COLOR.dark ? 'dark' : 'light'
    if (!pref) tag.media = `(prefers-color-scheme: ${scheme})`
    else tag.media = pref === scheme ? 'all' : 'not all'
  }
}
darkQuery?.addEventListener('change', syncDarkClass)

export function applyTheme(pref: ThemePref) {
  const root = document.documentElement
  if (pref === 'system') root.removeAttribute('data-theme')
  else root.setAttribute('data-theme', pref)
  syncDarkClass()
  syncBarColor()
}

export function setTheme(theme: ThemePref) {
  write(KEYS.theme, theme)
  ui.setState((s) => ({ ...s, theme }))
  applyTheme(theme)
}

export function cycleTheme() {
  const order: ThemePref[] = ['system', 'light', 'dark']
  setTheme(order[(order.indexOf(ui.state.theme) + 1) % order.length])
}

export function rememberOrg(slug: string) {
  if (ui.state.lastOrg === slug) return
  write(KEYS.org, slug)
  ui.setState((s) => ({ ...s, lastOrg: slug }))
}

export function rememberWelcomed(username: string) {
  write(KEYS.welcomed, username)
  ui.setState((s) => ({ ...s, welcomed: username, freshKey: null }))
}
export const setFreshKey = (freshKey: string) => ui.setState((s) => ({ ...s, freshKey }))

export const setPalette = (paletteOpen: boolean) => ui.setState((s) => ({ ...s, paletteOpen }))
export const setHelp = (helpOpen: boolean) => ui.setState((s) => ({ ...s, helpOpen }))
