import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { InputBase } from '@/components/base/input/input'
import { LinesSkeleton } from '../../components/loading'
import { FormError, FormNote, LoadError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { SwitchField } from '../../components/ui/switch-field'
import { useAction } from '../../hooks/use-action'
import { useSavePrefs } from '../../hooks/use-prefs'
import { api, TZ } from '../../lib/api'
import { prefsQuery } from '../../lib/queries'

/** The Monday digest: where it posts, whether it's on, and a test send. */
export function DigestSettings() {
  const q = useQuery(prefsQuery)
  const save = useSavePrefs()
  if (q.isError) return <LoadError what="your digest" error={q.error} onRetry={q.refetch} />
  if (!q.data) return <LinesSkeleton />
  const p = q.data
  const on = save.pending?.digest_enabled ?? p.digest_enabled
  const alerts = save.pending?.goal_alerts ?? p.goal_alerts
  const noGoals = p.weekly_goal_minutes === 0 && Object.keys(p.project_goals).length === 0

  return (
    <>
      <Webhook host={p.digest_host} />
      {p.digest_host && (
        <Setting
          title="Send the digest"
          about="Pause it any time; the address is kept. A test sends last week's digest now."
        >
          <SwitchField
            label="Send the digest"
            checked={on}
            onChange={(v) => save.run({ digest_enabled: v, timezone: TZ })}
          >
            {on ? 'Every Monday' : 'Paused'}
          </SwitchField>
          <SendTest />
        </Setting>
      )}
      {p.digest_host && p.digest_enabled && (
        <Setting
          title="Behind-pace heads-up"
          about="On Thursday at 9 AM, if your weekly or project goals are an hour or more behind pace, the same webhook gets a short note with what it takes to catch up. Weeks on track send nothing."
        >
          <SwitchField label="Behind-pace heads-up" checked={alerts} onChange={(v) => save.run({ goal_alerts: v })}>
            {alerts ? 'On Thursdays' : 'Off'}
          </SwitchField>
          {noGoals && <p>Set a goal above for this to have something to watch.</p>}
        </Setting>
      )}
      <FormError>{save.error}</FormError>
    </>
  )
}

function Webhook({ host }: { host?: string }) {
  const [url, setUrl] = useState('')
  const save = useSavePrefs(() => setUrl(''))
  return (
    <Setting
      title="Webhook"
      about="A Slack, Discord or Mattermost incoming webhook. Every Monday at 9 AM your time it gets last week: hours, goal, top projects, focus, streak and new records."
    >
      {host && (
        <p>
          Posting to <b>{host}</b>
        </p>
      )}
      <form
        className="inline-form"
        onSubmit={(e) => {
          e.preventDefault()
          save.run({ digest_url: url.trim(), timezone: TZ, digest_enabled: true })
        }}
      >
        <InputBase
          type="url"
          value={url}
          placeholder={host ? 'Replace with another address' : 'https://hooks.slack.com/services/…'}
          aria-label="Webhook address"
          onChange={(e) => setUrl(e.currentTarget.value)}
          fieldClassName="grow basis-64"
        />
        <Button type="submit" variant="secondary" disabled={!url.trim() || save.busy}>
          Save
        </Button>
      </form>
      {host && (
        <LinkButton
          variant="secondary"
          size="small"
          className="justify-self-start"
          disabled={save.busy}
          onClick={() => save.run({ digest_url: '' })}
        >
          Remove webhook
        </LinkButton>
      )}
      <FormError>{save.error}</FormError>
    </Setting>
  )
}

function SendTest() {
  const test = useAction(api.digestTest)
  return (
    <div className="actions">
      <Button variant="secondary" disabled={test.busy} onClick={() => test.run()}>
        {test.busy ? 'Sending…' : 'Send a test'}
      </Button>
      <FormNote>{test.done && 'Sent. Check your channel.'}</FormNote>
      <FormError>{test.error}</FormError>
    </div>
  )
}
