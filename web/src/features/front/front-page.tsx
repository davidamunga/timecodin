import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { InstallCommand } from '../../components/connect'
import { GitHubLink } from '../../components/github'
import { Wordmark } from '../../components/logo'
import { SkipLink } from '../../components/skip-link'
import { SourceNote } from '../../components/source-note'
import { RouterButton } from '../../components/ui/router-button'
import { useTitle } from '../../hooks/use-title'
import { REPO } from '../../lib/project'
import { SampleWeek } from './sample-week'

/** What TimeCodin is, for someone who isn't signed in. Only on servers whose
 * admin turned it on; the others open on the sign-in form. */
export function FrontPage({ signup }: { signup: boolean }) {
  useTitle('TimeCodin · Time tracking for Developers and Agents')
  const start = (
    <RouterButton to="/login" search={{ signup: signup || undefined }}>
      {signup ? 'Start tracking free' : 'Sign in'}
    </RouterButton>
  )
  return (
    <>
      <SkipLink />
      <header className="front-top">
        <span className="wordmark" role="img" aria-label="TimeCodin">
          <Wordmark />
        </span>
        <nav aria-label="TimeCodin">
          <Link to="/leaderboard/$">Leaderboard</Link>
          <Link to="/help">Help</Link>
          <GitHubLink />
          <Link to="/login" className="front-in">
            Sign in
          </Link>
          {signup && (
            <RouterButton to="/login" search={{ signup: true }} size="small">
              Sign up
            </RouterButton>
          )}
        </nav>
      </header>
      <main className="front">
        <section className="front-hero">
          <h1>Time tracking for Developers and Agents</h1>
          <p>
            See where your week in code went, and what your agents did beside you. It counts by itself, from the editor
            you already use.
          </p>
          <div className="invite-actions">
            {start}
            <RouterButton to="/leaderboard/$" variant="ghost">
              See the leaderboard
            </RouterButton>
          </div>
          {signup && <p className="muted small">Free and open source. No card, no timer.</p>}
        </section>
        <SampleWeek />
        <div className="front-facts">
          <Fact title="One command sets it up">
            <InstallCommand />
          </Fact>
          <Fact title="Works where you work">
            <p>
              VS Code, Cursor, Windsurf, VSCodium, Claude Code and Codex. Other editors connect through their WakaTime
              plugin.
            </p>
          </Fact>
          <Fact title="Your code stays with you">
            <p>
              TimeCodin never sends what’s in your files, or your prompts. Nothing about you is public until you turn it
              on.
            </p>
          </Fact>
          <Fact title="Yours to run">
            <p>
              Use it here, or{' '}
              <a href={`${REPO}#start`} target="_blank" rel="noreferrer">
                run it on your own server
              </a>
              . The code is open, and you can export everything at any time.
            </p>
          </Fact>
        </div>
        {signup && (
          <section className="front-end">
            <h2>See your first hour today</h2>
            {start}
          </section>
        )}
      </main>
      <SourceNote />
    </>
  )
}

function Fact({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section>
      <h2>{title}</h2>
      <div>{children}</div>
    </section>
  )
}
