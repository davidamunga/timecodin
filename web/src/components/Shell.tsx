import { useRef, type ReactNode } from 'react'
import { SourceNote } from './SourceNote'
import { Link, useNavigate } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { useSelector } from '@tanstack/react-store'
import { useFormatForDisplay, useHotkey, type DisplayHotkey } from '@tanstack/react-hotkeys'
import { Dialog, DialogBackdrop, DialogContent, DialogTitle } from '@ui-sdk/react/dialog'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandGroupLabel,
  CommandInput,
  CommandItem,
  CommandList,
} from '@ui-sdk/react/command'
import { api, type OrgListItem, type Role } from '../lib/api'
import { cycleTheme, setHelp, setPalette, ui } from '../lib/store'
import { Wordmark } from './Logo'

type Section = { key: string; label: string; to: string; keys: string; personal: boolean; minRole?: Role }

const SECTIONS: Section[] = [
  { key: 'overview', label: 'Overview', to: '/o/$org', keys: 'G O', personal: true },
  { key: 'agents', label: 'Agents', to: '/o/$org/agents', keys: 'G I', personal: true },
  { key: 'folders', label: 'Folders', to: '/o/$org/folders', keys: 'G F', personal: true },
  { key: 'teams', label: 'Teams', to: '/o/$org/teams', keys: 'G T', personal: false },
  { key: 'members', label: 'Members', to: '/o/$org/members', keys: 'G M', personal: false },
  { key: 'settings', label: 'Settings', to: '/o/$org/settings', keys: 'G S', personal: true },
]

/** Reached from the username in the top bar and the palette, not the tabs. */
const ACCOUNT: Section = { key: 'account', label: 'Account', to: '/o/$org/account', keys: 'G A', personal: true }

const THEME_LABEL = { system: 'Auto', light: 'Light', dark: 'Dark' } as const

export function Shell({
  username,
  demo,
  org,
  orgs,
  children,
}: {
  username: string
  demo?: boolean
  org: OrgListItem
  orgs: OrgListItem[]
  children: ReactNode
}) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const theme = useSelector(ui, (s) => s.theme)
  const display = useFormatForDisplay()
  const switcher = useRef<HTMLDetailsElement>(null)

  const sections = SECTIONS.filter((s) => s.personal || !org.personal)
  const params = { org: org.slug }
  const go = (to: string) => navigate({ to, params })

  async function signOut() {
    await api.logout().catch(() => {})
    qc.clear()
    await navigate({ to: '/login' })
  }

  // Keyboard first: every destination has a two-key sequence, shown in the
  // nav on hover and in the ? sheet.
  useHotkey('Mod+K', () => setPalette(true))
  useHotkey('?', () => setHelp(true))
  useHotkey(['G', 'O'], () => go('/o/$org'))
  useHotkey(['G', 'I'], () => go('/o/$org/agents'))
  useHotkey(['G', 'F'], () => go('/o/$org/folders'))
  useHotkey(['G', 'S'], () => go('/o/$org/settings'))
  useHotkey(['G', 'A'], () => go('/o/$org/account'))
  useHotkey(['G', 'T'], () => go('/o/$org/teams'), { enabled: !org.personal })
  useHotkey(['G', 'M'], () => go('/o/$org/members'), { enabled: !org.personal })
  useHotkey('Shift+T', () => cycleTheme())


  return (
    <div className="app">
      <header className="top">
        <div className="top-bar">
          <Link to="/o/$org" params={params} className="wordmark" aria-label="TimeCodin, overview">
            <Wordmark />
          </Link>
          <span aria-hidden className="muted">
            /
          </span>
          <details className="org-switch" ref={switcher}>
            <summary aria-label={`Organization: ${org.name}. Switch organization`}>
              <span className="org-name">
                <span>{org.name}</span>
              </span>
            </summary>
            <div className="org-menu" role="menu">
              {orgs.map((o) => (
                <Link
                  key={o.slug}
                  role="menuitem"
                  to="/o/$org"
                  params={{ org: o.slug }}
                  aria-current={o.slug === org.slug}
                  onClick={() => switcher.current?.removeAttribute('open')}
                >
                  <span>{o.name}</span>
                  <span className="small muted">{o.personal ? 'Personal' : o.role}</span>
                </Link>
              ))}
              <Link role="menuitem" to="/new" className="org-menu-new" onClick={() => switcher.current?.removeAttribute('open')}>
                <span>New organization</span>
              </Link>
            </div>
          </details>

          <div className="top-tools">
            <Link to="/o/$org/account" params={{ org: org.slug }} className="who-name" title="Account">
              {username}
            </Link>
            {demo && (
              <span className="tag" title="Changes are turned off for the shared demo account">
                Read-only demo
              </span>
            )}
            <button type="button" className="btn btn-quiet btn-sm jump" onClick={() => setPalette(true)} aria-keyshortcuts="Meta+K Control+K">
              <kbd>{display('Mod+K')}</kbd>
            </button>
            <button type="button" className="btn btn-quiet btn-sm" onClick={cycleTheme} aria-label={`Theme: ${THEME_LABEL[theme]}. Change theme`}>
              {THEME_LABEL[theme]}
            </button>
            <button type="button" className="btn btn-quiet btn-sm" onClick={signOut}>
              Sign out
            </button>
          </div>
        </div>

        <nav className="nav" aria-label="Sections">
          {sections.map((s) => (
            // The router sets aria-current="page" itself; overview must match exactly.
            <Link key={s.key} to={s.to} params={params} activeOptions={{ exact: s.key === 'overview' }}>
              {s.label}
            </Link>
          ))}
        </nav>
      </header>

      <main className="stage" id="main">
        {children}
      </main>
      <SourceNote />

      <Palette org={org} orgs={orgs} sections={sections} onSignOut={signOut} />
      <HelpSheet personal={org.personal} />
    </div>
  )
}

function Palette({
  org,
  orgs,
  sections,
  onSignOut,
}: {
  org: OrgListItem
  orgs: OrgListItem[]
  sections: Section[]
  onSignOut: () => void
}) {
  const open = useSelector(ui, (s) => s.paletteOpen)
  const navigate = useNavigate()
  const display = useFormatForDisplay()

  function run(value: string) {
    setPalette(false)
    const [kind, arg] = value.split(':')
    if (kind === 'go') navigate({ to: arg, params: { org: org.slug } })
    else if (kind === 'org') navigate({ to: '/o/$org', params: { org: arg } })
    else if (value === 'new-org') navigate({ to: '/new' })
    else if (value === 'theme') cycleTheme()
    else if (value === 'help') setHelp(true)
    else if (value === 'signout') onSignOut()
  }

  return (
    <Dialog open={open} onOpenChange={(next) => setPalette(next)}>
      <DialogBackdrop />
      <DialogContent className="sheet" aria-label="Command palette">
        <DialogTitle className="sr-only">Jump to</DialogTitle>
        <Command onAction={run}>
          <CommandInput aria-label="Search pages, organizations and actions" placeholder="Search pages and actions" />
          <CommandEmpty>No results.</CommandEmpty>
          <CommandList>
            <CommandGroup>
              <CommandGroupLabel>Go to · {org.name}</CommandGroupLabel>
              {[...sections, ACCOUNT].map((s) => (
                <CommandItem key={s.key} value={`go:${s.to}`} keywords={[s.label]}>
                  <span>{s.label}</span>
                  <kbd>{s.keys.split(' ').map((k) => display(k as DisplayHotkey)).join(' ')}</kbd>
                </CommandItem>
              ))}
            </CommandGroup>
            {orgs.length > 1 && (
              <CommandGroup>
                <CommandGroupLabel>Switch organization</CommandGroupLabel>
                {orgs
                  .filter((o) => o.slug !== org.slug)
                  .map((o) => (
                    <CommandItem key={o.slug} value={`org:${o.slug}`} keywords={[o.name, o.slug]}>
                      {o.name}
                      <span className="small">{o.role}</span>
                    </CommandItem>
                  ))}
              </CommandGroup>
            )}
            <CommandGroup>
              <CommandGroupLabel>Actions</CommandGroupLabel>
              <CommandItem value="new-org" keywords={['create', 'organization', 'company']}>
                New organization
              </CommandItem>
              <CommandItem value="theme" keywords={['dark', 'light', 'appearance']}>
                Change theme <kbd>{display('Shift+T')}</kbd>
              </CommandItem>
              <CommandItem value="help" keywords={['keyboard', 'shortcuts']}>
                Keyboard shortcuts <kbd>?</kbd>
              </CommandItem>
              <CommandItem value="signout" keywords={['logout', 'log out']}>
                Sign out
              </CommandItem>
            </CommandGroup>
          </CommandList>
        </Command>
      </DialogContent>
    </Dialog>
  )
}

function HelpSheet({ personal }: { personal: boolean }) {
  const open = useSelector(ui, (s) => s.helpOpen)
  const display = useFormatForDisplay()
  const keys = (k: string) => k.split(' ').map((p, i) => <kbd key={i}>{display(p as DisplayHotkey)}</kbd>)

  const rows: [string, string][] = [
    ['Overview', 'G O'],
    ['Agents', 'G I'],
    ['Folders', 'G F'],
    ...(!personal ? ([['Teams', 'G T'], ['Members', 'G M']] as [string, string][]) : []),
    ['Settings', 'G S'],
    ['Account', 'G A'],
  ]

  return (
    <Dialog open={open} onOpenChange={(next) => setHelp(next)}>
      <DialogBackdrop />
      <DialogContent className="sheet">
        <div className="sheet-pad">
          <DialogTitle>Keyboard shortcuts</DialogTitle>
          <dl className="keys">
            <h3>Anywhere</h3>
            <dt>Jump to anything</dt>
            <dd>{keys('Mod+K')}</dd>
            <dt>Change theme</dt>
            <dd>{keys('Shift+T')}</dd>
            <dt>This sheet</dt>
            <dd>
              <kbd>?</kbd>
            </dd>
            <h3>Go to</h3>
            {rows.map(([name, k]) => (
              <div key={name} style={{ display: 'contents' }}>
                <dt>{name}</dt>
                <dd>{keys(k)}</dd>
              </div>
            ))}
            <h3>Overview</h3>
            <dt>Last 7, 30, 90 days</dt>
            <dd>
              <kbd>1</kbd>
              <kbd>2</kbd>
              <kbd>3</kbd>
            </dd>
            <dt>Earlier / later period</dt>
            <dd>
              <kbd>[</kbd>
              <kbd>]</kbd>
            </dd>
          </dl>
        </div>
      </DialogContent>
    </Dialog>
  )
}
