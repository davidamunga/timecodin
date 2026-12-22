import { useFormatForDisplay, useHotkey } from '@tanstack/react-hotkeys'
import { useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useSelector } from '@tanstack/react-store'
import type { ReactNode } from 'react'
import { Chip } from '@/components/base/badges/chip'
import { Button } from '@/components/base/buttons/button'
import { Kbd } from '@/components/base/kbd/kbd'
import { Wordmark } from '../../components/logo'
import { SourceNote } from '../../components/source-note'
import { api, type OrgListItem } from '../../lib/api'
import { cycleTheme, setHelp, setPalette, ui } from '../../lib/store'
import { HelpSheet } from './help-sheet'
import { OrgSwitcher } from './org-switcher'
import { Palette } from './palette'
import { sectionsFor } from './sections'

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
          <OrgSwitcher org={org} orgs={orgs} />

          <div className="top-tools">
            <Link to="/o/$org/account" params={{ org: org.slug }} className="who-name" title="Account">
              {username}
            </Link>
            {demo && (
              <Chip variant="caption" color="neutral" title="Changes are turned off for the shared demo account">
                <span>
                  Read-only<span className="demo-long"> demo</span>
                </span>
              </Chip>
            )}
            <Button
              variant="ghost"
              size="small"
              className="max-sm:hidden"
              onClick={() => setPalette(true)}
              aria-label="Jump to anything"
              aria-keyshortcuts="Meta+K Control+K"
            >
              <Kbd>{display('Mod+K')}</Kbd>
            </Button>
            <Button
              variant="ghost"
              size="small"
              onClick={cycleTheme}
              aria-label={`Theme: ${THEME_LABEL[theme]}. Change theme`}
            >
              {THEME_LABEL[theme]}
            </Button>
            <Button variant="ghost" size="small" onClick={signOut}>
              Sign out
            </Button>
          </div>
        </div>

        <nav className="nav" aria-label="Sections">
          {sectionsFor(org).map((s) => (
            // The router sets aria-current="page" itself; overview must match exactly.
            <Link key={s.key} to={s.to} params={params} activeOptions={{ exact: s.key === 'overview' }}>
              {s.label}
            </Link>
          ))}
        </nav>
      </header>

      {/* biome-ignore lint/correctness/useUniqueElementIds: the one page landmark, and the target of the skip link */}
      <main className="stage" id="main">
        {children}
      </main>
      <SourceNote />

      <Palette org={org} orgs={orgs} onSignOut={signOut} />
      <HelpSheet org={org} />
    </div>
  )
}
