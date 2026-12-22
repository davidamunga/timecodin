import { useState } from 'react'
import { Link, useRouterState } from '@tanstack/react-router'
import { SectionHead } from './Masthead'
import type { AdminView } from '../lib/api'

const KEY = 'timecodin:update-later'

function later() {
  try {
    return localStorage.getItem(KEY)
  } catch {
    return null
  }
}

/** Tells the server's admin, on any page, that a newer version is out. "Later"
 * hides it in this browser until the version after. */
export function UpdateBanner({ org, tag }: { org: string; tag: string }) {
  const [hidden, setHidden] = useState(later)
  const here = useRouterState({ select: (s) => s.location.pathname.endsWith('/admin') })
  if (hidden === tag || here) return null
  return (
    <section className="join-requests" aria-label="New version">
      <div className="join-request">
        <p>
          <b>TimeCodin {tag}</b> is out.
        </p>
        <span className="row-actions">
          <Link to="/o/$org/admin" params={{ org }} className="btn btn-primary btn-sm">
            See what’s new
          </Link>
          <button
            type="button"
            className="btn btn-sm"
            onClick={() => {
              try {
                localStorage.setItem(KEY, tag)
              } catch {
                // Private windows may refuse; it is hidden for now all the same.
              }
              setHidden(tag)
            }}
          >
            Later
          </button>
        </span>
      </div>
    </section>
  )
}

/** The points of some release notes, as plain text: "**Bold** [link](url)"
 * reads "Bold link". Anything else in them is on the release's page. */
export function points(notes: string): string[] {
  const out: string[] = []
  for (const line of notes.split(/\r?\n/)) {
    if (/^[-*] /.test(line)) out.push(line.slice(2))
    else if (out.length && /^ +\S/.test(line)) out[out.length - 1] += ' ' + line.trim()
  }
  return out.map((p) => p.replace(/\[([^\]]*)\]\([^)]*\)/g, '$1').replace(/\*\*|`/g, ''))
}

/** On the Server page: which version this is, and how to get a newer one. */
export function VersionSection({ view: v }: { view: AdminView }) {
  const [copied, setCopied] = useState(false)
  const u = v.update
  const dev = v.version === 'dev'
  const news = u ? points(u.notes) : []
  return (
    <section className="section">
      <SectionHead title="Version" aside={<span className="muted small">{dev ? 'Your own build' : `This is v${v.version}`}</span>} />
      {u ? (
        <div className="setting">
          <div>
            <h3>{u.tag} is out</h3>
            {news.length > 0 && (
              <ul className="release-points">
                {news.map((p) => (
                  <li key={p}>{p}</li>
                ))}
              </ul>
            )}
            {u.page && (
              <p>
                <a href={u.page} target="_blank" rel="noreferrer">
                  Release notes
                </a>
              </p>
            )}
          </div>
          <div className="setting-control">
            <p>Run this on the server:</p>
            <code className="token-value">{v.update_command}</code>
            <span>
              <button
                type="button"
                className="btn btn-sm"
                onClick={() => {
                  navigator.clipboard?.writeText(v.update_command).then(
                    () => setCopied(true),
                    () => {},
                  )
                }}
              >
                {copied ? 'Copied' : 'Copy'}
              </button>
            </span>
          </div>
        </div>
      ) : (
        <p className="muted small">
          {v.update_check
            ? 'No newer version found. This server asks GitHub about once a day.'
            : dev
              ? 'Only released versions look for newer ones.'
              : 'This server doesn’t look for new versions: -update-check is off.'}
        </p>
      )}
    </section>
  )
}
