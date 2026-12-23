import { useFormatForDisplay, useHotkey } from '@tanstack/react-hotkeys'
import { useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useSelector } from '@tanstack/react-store'
import type { ReactNode } from 'react'
import { Chip } from '@/components/base/badges/chip'
import { Button } from '@/components/base/buttons/button'
import { Kbd } from '@/components/base/kbd/kbd'
import { GitHubLink } from '../../components/github'
import { Wordmark } from '../../components/logo'
import { PersonAvatar } from '../../components/person-avatar'
import { SkipLink } from '../../components/skip-link'
import { SourceNote } from '../../components/source-note'
import { api, type OrgListItem } from '../../lib/api'
import { cycleTheme, setHelp, setPalette, ui } from '../../lib/store'
import { HelpSheet } from './help-sheet'
import { InShell } from './in-shell'
import { OrgSwitcher } from './org-switcher'
import { Palette } from './palette'
import { SectionNav } from './section-nav'

const THEME_LABEL = { system: 'Auto', light: 'Light', dark: 'Dark' } as const

export function Shell({
  username,
  avatar,
  demo,
  admin,
  org,
  orgs,
  children,
}: {
  username: string
  avatar?: number
  demo?: boolean
  admin?: boolean
  org: OrgListItem
  orgs: OrgListItem[]
  children: ReactNode
}) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const theme = useSelector(ui, (s) => s.theme)
  const display = useFormatForDisplay()

  const params = { org: org.slug }
  const go = (to: string, search?: { mine: true }) => navigate({ to, params, search })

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
  useHotkey(['G', 'P'], () => go('/o/$org/progress'))
  useHotkey(['G', 'I'], () => go('/o/$org/agents'))
  useHotkey(['G', 'F'], () => go('/o/$org/folders'))
  useHotkey(['G', 'L'], () => go('/leaderboard', { mine: true }))
  useHotkey(['G', 'R'], () => go('/groups'))
  useHotkey(['G', 'S'], () => go('/o/$org/settings'))
  useHotkey(['G', 'A'], () => go('/o/$org/account'))
  useHotkey(['G', 'T'], () => go('/o/$org/teams'), { enabled: !org.personal })
  useHotkey(['G', 'M'], () => go('/o/$org/members'), { enabled: !org.personal })
  useHotkey(['G', 'V'], () => go('/o/$org/admin'), { enabled: Boolean(admin) })
  useHotkey('Shift+T', () => cycleTheme())

  return (
    <div className="app">
      <SkipLink />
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
            <Link to="/o/$org/account" params={{ org: org.slug }} className="person who-name" title="Account">
              <PersonAvatar username={username} version={avatar} size="sm" />
              <span className="max-sm:sr-only">{username}</span>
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
              className="min-w-14"
              onClick={cycleTheme}
              aria-label={`Theme: ${THEME_LABEL[theme]}. Change theme`}
            >
              {THEME_LABEL[theme]}
            </Button>
            <GitHubLink />
            <Button variant="ghost" size="small" onClick={signOut}>
              Sign out
            </Button>
          </div>
        </div>

        <SectionNav org={org} />
      </header>

      <main className="stage">
        <InShell value>{children}</InShell>
      </main>
      <SourceNote />

      <Palette org={org} orgs={orgs} admin={admin} onSignOut={signOut} />
      <HelpSheet org={org} admin={admin} />
    </div>
  )
}
