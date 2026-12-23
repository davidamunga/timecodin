import { useInfiniteQuery } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { SectionHead } from '../../components/masthead'
import { EventLog } from '../../components/ui/event-log'
import { type Segment, Segmented } from '../../components/ui/segmented'
import type { EventKind, ServerEvent } from '../../lib/api'
import { serverEventsQuery } from '../../lib/queries'

const KINDS: Segment<EventKind>[] = [
  { value: 'all', label: 'All' },
  { value: 'admin', label: 'Admins' },
  { value: 'security', label: 'Accounts' },
  { value: 'server', label: 'Server' },
]

/** What someone did, after their name. {} is who or what they did it to; at the
 * end when there is none. */
const DID: Record<string, string> = {
  'signin.admin': 'signed in, as an admin',
  'account.create': 'made an account',
  'account.delete': 'deleted their account',
  'password.change': 'changed their password',
  'password.reset': 'reset their password by email',
  '2fa.on': 'turned on two-step sign-in',
  '2fa.off': 'turned off two-step sign-in',
  '2fa.recovery': 'made new recovery codes',
  'passkey.add': 'added a passkey',
  'passkey.remove': 'removed a passkey',
  'method.add': 'connected a sign-in method',
  'method.remove': 'removed a sign-in method',
  'email.set': 'confirmed an email address',
  'email.remove': 'removed their email address',
  'key.new': 'made a new API key',
  'computer.add': 'allowed a computer',
  'computer.remove': 'removed a computer',
  'token.new': 'made a read-only token',
  'token.remove': 'removed a read-only token',
  'forward.on': 'started copying their time to another server',
  'org.delete': 'deleted the organization',
  // What an admin did
  'admin.signup': 'changed who can sign up',
  'admin.front_page': 'changed what visitors see first',
  'admin.two_factor': 'changed the two-step rule for admins',
  'user.create': 'made the account',
  'user.password': 'set a new password for',
  'user.2fa_off': 'turned off two-step sign-in for',
  'user.board_off': 'took {} off the leaderboard',
  'user.board_on': 'let {} back on the leaderboard',
  'user.suspend': 'suspended',
  'user.unsuspend': 'let {} back in',
  'user.delete': 'deleted the account',
  'group.delete': 'deleted the group',
}

const SETTINGS: Record<string, Record<string, string>> = {
  'admin.signup': { on: 'opened signups to anyone', off: 'closed signups' },
  'admin.front_page': { on: 'turned on the front page', off: 'turned off the front page' },
  'admin.two_factor': {
    on: 'made two-step sign-in a must for admins',
    off: 'stopped asking admins for two-step sign-in',
  },
}

function say(e: ServerEvent): ReactNode {
  const more = e.detail && <span className="muted">{` · ${e.detail}`}</span>
  switch (e.action) {
    case 'server.update':
      return <>Updated{more}</>
    case 'server.backup':
      return <>Backed up{more}</>
    case 'server.restore':
      return 'Restored from a backup'
    case 'server.encrypt':
      return 'Encrypted the names and secrets already in the database'
    case 'address.blocked':
      return 'Blocked an address for a while after too many wrong guesses'
    case 'signin.password_wrong':
      return (
        <>
          <b>{e.detail}</b> wrong passwords for <b>{e.target}</b> within 15 minutes
        </>
      )
    case 'signin.code_wrong':
      return (
        <>
          <b>{e.detail}</b> wrong two-step codes for <b>{e.target}</b> within an hour, after the right password
        </>
      )
  }
  const setting = SETTINGS[e.action]?.[e.detail ?? '']
  const [before, after] = (setting ?? DID[e.action] ?? e.action).split(' {}')
  return (
    <>
      {e.actor ? <b>{e.actor}</b> : 'A command on the server'} {before}
      {e.target && (
        <>
          {' '}
          <b>{e.target}</b>
        </>
      )}
      {after}
      {!setting && more}
    </>
  )
}

export function ServerActivity() {
  const [kind, setKind] = useState<EventKind>('all')
  const q = useInfiniteQuery(serverEventsQuery(kind))
  return (
    <section className="section">
      <SectionHead title="Activity" />
      <p className="muted small mb-4!">
        Admin and server entries stay for a year, entries about accounts for 90 days. People’s everyday sign-ins aren’t
        listed here; they see their own on their account page.
      </p>
      <div className="mb-4">
        <Segmented label="Show" value={kind} onChange={setKind} options={KINDS} />
      </div>
      <EventLog query={q} say={say} empty="Nothing yet. It starts with the version that added this list." />
    </section>
  )
}
