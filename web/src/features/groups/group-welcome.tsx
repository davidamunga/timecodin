import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { RouterButton } from '@/components/ui/router-button'
import { Brace } from '../../components/braced-total'
import { Wordmark } from '../../components/logo'
import { SourceNote } from '../../components/source-note'
import { useTitle } from '../../hooks/use-title'
import type { Group } from '../../lib/api'
import { plural } from '../../lib/format'
import { configQuery } from '../../lib/queries'

/** What an invite to a group opens: the group, one button to join, and for
 * someone new, how to get from here to their first coding time in it. */
export function GroupWelcome({ group: g, next, children }: { group: Group; next: string; children?: ReactNode }) {
  useTitle(g.private ? `You’re invited to ${g.name}` : `Join ${g.name}`)
  return (
    <main className="invite">
      <span className="wordmark" role="img" aria-label="TimeCodin">
        <Wordmark />
      </span>
      <header className="invite-head">
        <p className="muted">You’re invited to</p>
        <h1 className="invite-name">
          <Brace side="left" />
          <bdi>{g.name}</bdi>
          <Brace side="right" />
        </h1>
        {g.description && <p className="lede">{g.description}</p>}
        <p className="muted small">
          {g.private ? 'Private' : 'Public'} group · {plural(g.member_count, 'member')}
        </p>
      </header>
      {children ?? <NewHere next={next} />}
      <p className="invite-note muted small">
        {g.private ? 'Members' : 'Anyone signed in here'} will see your name, picture, country, coding time and top
        languages. Never your projects or code.
      </p>
      <SourceNote />
    </main>
  )
}

function NewHere({ next }: { next: string }) {
  const { data: config } = useQuery(configQuery)
  if (!config) return null
  if (!config.signup)
    return (
      <div className="invite-actions">
        <RouterButton to="/login" search={{ next }}>
          Sign in to join
        </RouterButton>
      </div>
    )
  const outside = config.providers.map((p) => p.name)
  return (
    <>
      <div className="invite-actions">
        <RouterButton to="/login" search={{ next, signup: true }}>
          Join the group
        </RouterButton>
        <RouterButton to="/login" search={{ next }} variant="ghost">
          I have an account
        </RouterButton>
      </div>
      <section className="invite-steps" aria-label="How it works">
        <p>TimeCodin records your coding time from the editor you already use, so you can see where you stand.</p>
        <ol>
          <Step n={1} title="Create your account">
            {outside.length > 0
              ? `Use ${outside.join(', ')} or a username and password.`
              : 'A username and password is all it takes.'}
          </Step>
          <Step n={2} title="Connect your editor">
            One command sets up VS Code, Cursor, Windsurf and VSCodium. WakaTime plugins for other editors work too.
          </Step>
          <Step n={3} title="Write some code">
            Your time shows up in the group by itself.
          </Step>
        </ol>
      </section>
    </>
  )
}

function Step({ n, title, children }: { n: number; title: string; children: ReactNode }) {
  return (
    <li className="connect-step">
      <span className="connect-mark num" aria-hidden>
        {n}
      </span>
      <div>
        <h2>{title}</h2>
        <p>{children}</p>
      </div>
    </li>
  )
}
