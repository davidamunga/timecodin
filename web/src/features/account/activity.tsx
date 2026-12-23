import { useInfiniteQuery } from '@tanstack/react-query'
import { EventLog } from '../../components/ui/event-log'
import { Setting } from '../../components/ui/setting'
import type { ServerEvent } from '../../lib/api'
import { accountEventsQuery } from '../../lib/queries'

const HAPPENED: Record<string, string> = {
  signin: 'Signed in',
  'signin.admin': 'Signed in',
  'signout.others': 'Signed out every other browser',
  'data.export': 'Exported your data',
  'account.create': 'Account made',
  'password.change': 'Password changed',
  'password.reset': 'Password reset by email',
  '2fa.on': 'Two-step sign-in turned on',
  '2fa.off': 'Two-step sign-in turned off',
  '2fa.recovery': 'New recovery codes made',
  'passkey.add': 'Passkey added',
  'passkey.remove': 'Passkey removed',
  'method.add': 'Sign-in method connected',
  'method.remove': 'Sign-in method removed',
  'email.set': 'Email address confirmed',
  'email.remove': 'Email address removed',
  'key.new': 'New API key made',
  'computer.add': 'Computer allowed',
  'computer.remove': 'Computer removed',
  'token.new': 'Read-only token made',
  'token.remove': 'Read-only token removed',
  'forward.on': 'Copying time to another server turned on',
  'org.delete': 'Organization deleted',
  // By whoever runs the server
  'user.create': 'An admin made this account',
  'user.password': 'An admin set a new password',
  'user.2fa_off': 'An admin turned off two-step sign-in',
  'user.board_off': 'An admin took you off the leaderboard',
  'user.board_on': 'An admin let you back on the leaderboard',
}

function say(e: ServerEvent) {
  if (e.action === 'signin.password_wrong') return `${e.detail} wrong passwords within 15 minutes`
  if (e.action === 'signin.code_wrong') return `${e.detail} wrong two-step codes within an hour, after your password`
  const more = [e.action === 'org.delete' && e.target, e.detail].filter(Boolean).join(' · ')
  return (
    <>
      {HAPPENED[e.action] ?? e.action}
      {more && <span className="muted">{` · ${more}`}</span>}
    </>
  )
}

export function AccountActivity() {
  const q = useInfiniteQuery(accountEventsQuery)
  return (
    <Setting
      title="Activity"
      about="Sign-ins and security changes on your account in the last 90 days, with the address each came from. If something here wasn’t you, change your password."
    >
      <EventLog query={q} say={say} empty="Nothing yet. Your next sign-in shows up here." />
    </Setting>
  )
}
