import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { FormError, FormNote } from '../../components/ui/feedback'
import { TextField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import { SwitchField } from '../../components/ui/switch-field'
import { useAction } from '../../hooks/use-action'
import { type AccountEmail, api } from '../../lib/api'
import { accountQuery } from '../../lib/queries'

/** One of several things a section can do, and what to say once it's done. */
type Step = { do: () => Promise<unknown>; said?: string }
const step = (s: Step) => s.do().then(() => s.said ?? null)

export function EmailSetting({
  email,
  canEmail,
  bounced,
}: {
  email: AccountEmail
  canEmail: boolean
  bounced: string
}) {
  const [editing, setEditing] = useState(false)
  const act = useAction(step, { onSuccess: () => setEditing(false), refresh: [accountQuery.queryKey] })
  const none = !email.email && !email.pending

  return (
    <Setting
      title="Email"
      about="For password reset links, invites, security notices and the reports you choose. It isn’t shown to anyone."
    >
      {email.email && (
        <p>
          <b>{email.email}</b> <span className="muted">confirmed</span>
        </p>
      )}
      {email.email && bounced && (
        <FormError>
          Email to this address bounced, so TimeCodin stopped sending to it. The mail server said: {bounced}{' '}
          <LinkButton
            size="small"
            disabled={act.busy}
            onClick={() => act.run({ do: api.retryBounced, said: 'TimeCodin will send to it again.' })}
          >
            Try again
          </LinkButton>
        </FormError>
      )}
      {email.pending && (
        <p>
          Waiting for you to open the link sent to <b>{email.pending}</b>.{' '}
          {canEmail && (
            <LinkButton
              size="small"
              disabled={act.busy}
              onClick={() => act.run({ do: api.resendEmail, said: 'Sent it again.' })}
            >
              Send it again
            </LinkButton>
          )}
        </p>
      )}
      {canEmail && (editing || none) ? (
        <EmailForm
          label={email.email ? 'New email' : 'Email'}
          busy={act.busy}
          onSend={(to) => act.run({ do: () => api.setEmail(to), said: 'Check your inbox for a link to confirm it.' })}
          onCancel={editing ? () => setEditing(false) : undefined}
        />
      ) : (
        <div className="actions">
          {canEmail && (
            <Button variant="secondary" onClick={() => setEditing(true)}>
              Change
            </Button>
          )}
          <Button
            variant="ghost"
            disabled={act.busy}
            onClick={() => act.run({ do: api.deleteEmail, said: 'Removed.' })}
          >
            Remove
          </Button>
        </div>
      )}
      <FormNote>{act.data}</FormNote>
      <FormError>{act.error}</FormError>
    </Setting>
  )
}

function EmailForm({
  label,
  busy,
  onSend,
  onCancel,
}: {
  label: string
  busy: boolean
  onSend: (email: string) => void
  onCancel?: () => void
}) {
  const [address, setAddress] = useState('')
  return (
    <form
      className="stack"
      onSubmit={(e) => {
        e.preventDefault()
        onSend(address.trim())
      }}
    >
      <TextField
        label={label}
        type="email"
        value={address}
        onChange={setAddress}
        autoComplete="email"
        placeholder="you@example.com"
      />
      <div className="actions">
        <Button type="submit" variant="secondary" disabled={busy || !address.includes('@')}>
          {busy ? 'Sending…' : 'Send a link to confirm'}
        </Button>
        {onCancel && (
          <Button variant="ghost" onClick={onCancel}>
            Cancel
          </Button>
        )}
      </div>
    </form>
  )
}

export function WeeklyReport({ on }: { on: boolean }) {
  const save = useAction(api.setWeeklyReport, { refresh: [accountQuery.queryKey] })
  const send = useAction(api.sendTestReport)
  const shown = save.pending ?? on
  return (
    <Setting
      title="Weekly report"
      about="Last week’s coding time, top projects and goals, sent to your email on Monday morning. Skipped after a week with no coding."
    >
      <SwitchField label="Weekly report" checked={shown} disabled={save.busy} onChange={save.run}>
        {shown ? 'On' : 'Off'}
      </SwitchField>
      {on && (
        <Button variant="ghost" className="self-start" disabled={send.busy} onClick={() => send.run()}>
          Send last week’s now
        </Button>
      )}
      <FormNote>{send.done && 'On its way. It can take a minute to arrive.'}</FormNote>
      <FormError>{save.error ?? send.error}</FormError>
    </Setting>
  )
}
