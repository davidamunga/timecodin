import { useQuery, useQueryClient } from '@tanstack/react-query'
import { CopyButton } from '../../components/ui/copy-button'
import { FormError } from '../../components/ui/feedback'
import { CheckField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import { SwitchField } from '../../components/ui/switch-field'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { keys, profileQuery } from '../../lib/queries'

/** Who can see your time: your page, the leaderboard and the badge. */
export function PublicProfile({ username }: { username: string }) {
  const qc = useQueryClient()
  const q = useQuery(profileQuery)
  const save = useAction(api.setProfile, {
    onSuccess: (p) => qc.setQueryData(profileQuery.queryKey, p),
    refresh: [keys.leaderboard, keys.groups, keys.public],
  })
  const p = q.data && { ...q.data, ...save.pending }
  const shared = !!p?.public

  return (
    <>
      <Setting
        title="Share my coding time"
        about="Turns on a public page and a README badge with your totals, languages, editors, level and achievements. Nothing is public until you switch this on."
      >
        <SwitchField
          label="Share my coding time"
          checked={shared}
          disabled={!p}
          onChange={(v) =>
            save.run(
              v ? { public: true } : { public: false, show_projects: false, leaderboard: false, hireable: false },
            )
          }
        >
          {shared ? 'Public' : 'Private'}
        </SwitchField>
        {shared && (
          <>
            <CheckField checked={!!p?.show_projects} onChange={(v) => save.run({ show_projects: v })}>
              Also show project names
            </CheckField>
            <CheckField checked={!!p?.hireable} onChange={(v) => save.run({ hireable: v })}>
              Show that I’m open to work
            </CheckField>
            {p?.hireable && (
              <p className="muted small">
                A badge beside your name on your page and the leaderboard. Say how to reach you in your introduction.
              </p>
            )}
          </>
        )}
        <FormError>{save.error}</FormError>
      </Setting>
      <Setting
        title="Leaderboard"
        about="Ranks you with everyone else who joined, by time coded in the last 7 or 30 days. Anyone can see it. Needs a public page."
      >
        <SwitchField
          label="Be on the leaderboard"
          checked={!!p?.leaderboard}
          disabled={!shared}
          onChange={(v) => save.run({ leaderboard: v })}
        >
          {p?.leaderboard ? 'On the leaderboard' : 'Not on it'}
        </SwitchField>
        {p?.off_leaderboard && <p>The server’s admin keeps this account off the leaderboard.</p>}
      </Setting>
      {shared && <Badge username={username} withProjects={!!p?.show_projects} />}
    </>
  )
}

function Badge({ username, withProjects }: { username: string; withProjects: boolean }) {
  const origin = window.location.origin
  const image = `${origin}/api/public/users/${username}/badge.svg`
  const page = `${origin}/u/${username}`
  const markdown = `[![Coding time](${image})](${page})`
  return (
    <Setting
      title="Badge"
      about={
        <p>
          Paste this into a README. Add <code>?days=7</code> or <code>?days=365</code> for another period
          {withProjects && (
            <>
              , or <code>?project=name</code> for one project
            </>
          )}
          . Your page is at{' '}
          <a href={page} target="_blank" rel="noreferrer">
            /u/{username}
          </a>
          .
        </p>
      }
    >
      <img src={image} alt="Your coding time badge" className="justify-self-start!" />
      <pre className="plain-input snippet">{markdown}</pre>
      <div>
        <CopyButton text={markdown} label="Copy Markdown" />
      </div>
    </Setting>
  )
}
