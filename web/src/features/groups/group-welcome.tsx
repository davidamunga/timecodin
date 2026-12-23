import type { ReactNode } from 'react'
import { Brace } from '../../components/braced-total'
import { Wordmark } from '../../components/logo'
import { SourceNote } from '../../components/source-note'
import { useTitle } from '../../hooks/use-title'
import type { Group } from '../../lib/api'
import { plural } from '../../lib/format'
import { NewHere } from './new-here'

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
        {g.description && (
          <p className="lede">
            <bdi>{g.description}</bdi>
          </p>
        )}
        <p className="muted small">
          {g.private ? 'Private' : 'Public'} group · {plural(g.member_count, 'member')}
        </p>
      </header>
      {children ?? <NewHere next={next} action="Join the group" signIn="Sign in to join" />}
      <p className="invite-note muted small">
        {g.private ? 'Members' : 'Anyone signed in here'} will see your name, picture, country, coding time and top
        languages. Never your projects or code.
      </p>
      <SourceNote />
    </main>
  )
}
