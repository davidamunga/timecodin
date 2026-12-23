import { Brace } from '../../components/braced-total'
import { Wordmark } from '../../components/logo'
import { SourceNote } from '../../components/source-note'
import { useTitle } from '../../hooks/use-title'
import { NewHere } from './new-here'

/** Groups, to someone who isn't signed in. */
export function GroupsWelcome() {
  useTitle('Code together')
  return (
    <main className="invite">
      <span className="wordmark" role="img" aria-label="TimeCodin">
        <Wordmark />
      </span>
      <header className="invite-head">
        <h1 className="invite-name">
          <Brace side="left" />
          Code together
          <Brace side="right" />
        </h1>
        <p className="lede">Start a group with friends, classmates or a community, and see who coded what this week.</p>
      </header>
      <NewHere next="/groups" action="Start a group" signIn="Sign in to see groups" />
      <p className="invite-note muted small">
        Members see your name, picture, country, coding time and top languages. Never your projects or code.
      </p>
      <SourceNote />
    </main>
  )
}
