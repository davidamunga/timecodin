import { createFileRoute } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import changelog from '../../../CHANGELOG.md?raw'
import { SectionHead } from '../components/masthead'
import { StartFree } from '../components/start-free'
import { InfoPage } from '../components/ui/info-page'
import { useTitle } from '../hooks/use-title'
import { useVersion } from '../hooks/use-version'
import { type Inline, parseChangelog, parseInline } from '../lib/changelog'

export const Route = createFileRoute('/changelog')({ component: Changelog })

const RELEASES = parseChangelog(changelog)

function Changelog() {
  useTitle('What’s new')
  const version = useVersion()
  return (
    <InfoPage title="What’s new" intro="What changed in each version of TimeCodin, newest first.">
      {RELEASES.map((r) => (
        <section key={r.version} className="section" id={`v${r.version}`} aria-label={`Version ${r.version}`}>
          <SectionHead
            title={r.version}
            aside={r.version === version && <span className="muted small">this server’s version</span>}
          />
          {r.intro.map((p) => (
            <p key={p}>{words(p)}</p>
          ))}
          <ul className="changes">
            {r.changes.map((c) => (
              <li key={c}>{words(c)}</li>
            ))}
          </ul>
        </section>
      ))}
      <StartFree title="New here?" />
    </InfoPage>
  )
}

const words = (text: string) => parseInline(text).map(show)

function show(part: Inline, i: number): ReactNode {
  const key = `${i}`
  if ('text' in part) return part.text
  if ('code' in part) return <code key={key}>{part.code}</code>
  if ('bold' in part) return <b key={key}>{part.bold.map(show)}</b>
  return (
    <a key={key} href={part.href} target="_blank" rel="noreferrer">
      {part.label}
    </a>
  )
}
