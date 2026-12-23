import { type DisplayHotkey, useFormatForDisplay } from '@tanstack/react-hotkeys'
import { useNavigate } from '@tanstack/react-router'
import { useSelector } from '@tanstack/react-store'
import {
  CommandPalette,
  CommandPaletteItem,
  CommandPaletteSection,
} from '@/components/base/command-palette/command-palette'
import type { OrgListItem } from '../../lib/api'
import { cycleTheme, setHelp, setPalette, ui } from '../../lib/store'
import { placesFor } from './sections'

/** Jump to a page, another organization or an action by typing. */
export function Palette({
  org,
  orgs,
  admin,
  onSignOut,
}: {
  org: OrgListItem
  orgs: OrgListItem[]
  admin?: boolean
  onSignOut: () => void
}) {
  const open = useSelector(ui, (s) => s.paletteOpen)
  const navigate = useNavigate()
  const display = useFormatForDisplay()

  const places = placesFor(org, admin)

  function run(value: string) {
    setPalette(false)
    const [kind, arg] = value.split(':')
    if (kind === 'go') {
      const s = places.find((p) => p.key === arg)
      if (s) navigate({ to: s.to, params: { org: org.slug }, search: s.search })
    } else if (kind === 'org') navigate({ to: '/o/$org', params: { org: arg } })
    else if (kind === 'page') navigate({ to: arg })
    else if (value === 'new-org') navigate({ to: '/new' })
    else if (value === 'theme') cycleTheme()
    else if (value === 'help') setHelp(true)
    else if (value === 'signout') onSignOut()
  }

  return (
    <CommandPalette
      isOpen={open}
      onOpenChange={setPalette}
      // The shell owns the shortcut, with the others.
      shortcut={false}
      aria-label="Search pages, organizations and actions"
      placeholder="Search pages and actions"
      emptyState="No results."
      onAction={(key) => run(String(key))}
    >
      <CommandPaletteSection title={`Go to · ${org.name}`}>
        {places.map((s) => (
          <CommandPaletteItem
            key={s.key}
            id={`go:${s.key}`}
            shortcut={s.keys
              .split(' ')
              .map((k) => display(k as DisplayHotkey))
              .join(' ')}
          >
            {s.label}
          </CommandPaletteItem>
        ))}
      </CommandPaletteSection>
      {orgs.length > 1 && (
        <CommandPaletteSection title="Switch organization">
          {orgs
            .filter((o) => o.slug !== org.slug)
            .map((o) => (
              <CommandPaletteItem
                key={o.slug}
                id={`org:${o.slug}`}
                textValue={`${o.name} ${o.slug}`}
                description={o.role}
              >
                {o.name}
              </CommandPaletteItem>
            ))}
        </CommandPaletteSection>
      )}
      <CommandPaletteSection title="Actions">
        <CommandPaletteItem id="new-org" textValue="New organization create company">
          New organization
        </CommandPaletteItem>
        <CommandPaletteItem id="theme" textValue="Change theme dark light appearance" shortcut={display('Shift+T')}>
          Change theme
        </CommandPaletteItem>
        <CommandPaletteItem id="help" textValue="Keyboard shortcuts" shortcut="?">
          Keyboard shortcuts
        </CommandPaletteItem>
        <CommandPaletteItem id="page:/help" textValue="Help questions support docs">
          Help
        </CommandPaletteItem>
        <CommandPaletteItem id="page:/changelog" textValue="What’s new changelog version releases">
          What’s new
        </CommandPaletteItem>
        <CommandPaletteItem id="page:/about" textValue="About TimeCodin contributors GitHub">
          About TimeCodin
        </CommandPaletteItem>
        <CommandPaletteItem id="signout" textValue="Sign out logout log out">
          Sign out
        </CommandPaletteItem>
      </CommandPaletteSection>
    </CommandPalette>
  )
}
