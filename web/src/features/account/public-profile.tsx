import { useQuery, useQueryClient } from '@tanstack/react-query'
import { CopyButton } from '../../components/ui/copy-button'
import { FormError } from '../../components/ui/feedback'
import { CheckField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import { SwitchField } from '../../components/ui/switch-field'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { profileQuery } from '../../lib/queries'

export function PublicProfile({ username }: { username: string }) {
  const qc = useQueryClient()
  const q = useQuery(profileQuery)
  const save = useAction(api.setProfile, { onSuccess: (p) => qc.setQueryData(profileQuery.queryKey, p) })
  const p = save.pending ?? q.data ?? { public: false, show_projects: false }

  return (
    <>
      <Setting
        title="Share my coding time"
        about="Turns on a public page and a README badge with your totals, languages and editors. Nothing is public until you switch this on."
      >
        <SwitchField
          label="Share my coding time"
          checked={p.public}
          disabled={!q.data}
          onChange={(v) => save.run({ public: v, show_projects: v && p.show_projects })}
        >
          {p.public ? 'Public' : 'Private'}
        </SwitchField>
        {p.public && (
          <CheckField checked={p.show_projects} onChange={(v) => save.run({ ...p, show_projects: v })}>
            Also show project names
          </CheckField>
        )}
        <FormError>{save.error}</FormError>
      </Setting>
      {p.public && <Badge username={username} withProjects={p.show_projects} />}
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
