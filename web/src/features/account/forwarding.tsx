import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { LinesSkeleton } from '../../components/loading'
import { FormError, LoadError } from '../../components/ui/feedback'
import { CheckField, SecretField, TextField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api, type Forward } from '../../lib/api'
import { at } from '../../lib/format'
import { forwardQuery } from '../../lib/queries'

const withoutPath = (url: string) => url.replace(/\/api\/v1$/, '')

/** Copies every heartbeat to a second WakaTime-compatible server, so a
 * private local install can still feed a team's hosted leaderboard. */
export function Forwarding() {
  const qc = useQueryClient()
  const q = useQuery(forwardQuery)
  const [editing, setEditing] = useState(false)
  const store = (forward: Forward | null) => qc.setQueryData(forwardQuery.queryKey, { forward })

  if (q.isPending) return <LinesSkeleton />
  if (!q.data) return <LoadError what="where your time is sent" error={q.error} onRetry={q.refetch} />
  const f = q.data.forward
  if (f && !editing) return <ForwardStatus forward={f} onChange={store} onEdit={() => setEditing(true)} />
  return (
    <ForwardForm
      current={f}
      onCancel={() => setEditing(false)}
      onSaved={(next) => {
        store(next)
        setEditing(false)
      }}
    />
  )
}

function ForwardStatus({
  forward: f,
  onChange,
  onEdit,
}: {
  forward: Forward
  onChange: (f: Forward | null) => void
  onEdit: () => void
}) {
  const toggle = useAction(() => api.toggleForward(!f.enabled), { onSuccess: (r) => onChange(r.forward) })
  const stop = useAction(api.deleteForward, { onSuccess: () => onChange(null) })
  const busy = toggle.busy || stop.busy
  return (
    <Setting
      title={`Sending to ${withoutPath(f.url).replace(/^https?:\/\//, '')}`}
      about={
        <p>
          <Progress forward={f} /> Key ending <code>{f.key_hint}</code>.
        </p>
      }
    >
      <div className="actions">
        <Button variant="secondary" disabled={busy} onClick={() => toggle.run()}>
          {f.enabled ? 'Pause' : 'Resume'}
        </Button>
        <Button variant="ghost" disabled={busy} onClick={onEdit}>
          Change
        </Button>
        <Button variant="ghost" disabled={busy} onClick={() => stop.run()}>
          Stop sending
        </Button>
      </div>
      <FormError>{toggle.error ?? stop.error}</FormError>
    </Setting>
  )
}

function Progress({ forward: f }: { forward: Forward }) {
  if (f.last_error) return <span className="field-error">Last attempt failed: {f.last_error}. It will retry.</span>
  if (!f.enabled) return 'Paused. Nothing is sent until you resume; activity in the meantime is sent when you do.'
  if (!f.last_ok) return 'Waiting for new activity.'
  return `${f.sent.toLocaleString()} heartbeats sent, last ${at.ago(f.last_ok)}. New activity goes out within a minute.`
}

function ForwardForm({
  current,
  onSaved,
  onCancel,
}: {
  current: Forward | null
  onSaved: (f: Forward) => void
  onCancel: () => void
}) {
  const [url, setUrl] = useState(current ? withoutPath(current.url) : '')
  const [key, setKey] = useState('')
  const [history, setHistory] = useState(false)
  const save = useAction(() => api.setForward({ url, api_key: key, history }), { onSuccess: (r) => onSaved(r.forward) })
  return (
    <Setting
      title="Forward heartbeats"
      about="Keep everything here and also send a copy to your team’s TimeCodin, or to wakatime.com. Use your API key from that server. It is checked before saving."
    >
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          save.run()
        }}
      >
        <TextField
          label="Server address"
          value={url}
          onChange={setUrl}
          placeholder="https://timecodin.example.com"
          autoComplete="url"
        />
        <SecretField label="API key on that server" value={key} onChange={setKey} autoComplete="off" />
        <CheckField checked={history} onChange={setHistory}>
          Also send everything recorded so far
        </CheckField>
        <div className="actions">
          <Button type="submit" disabled={save.busy || !url.trim() || !key.trim()}>
            {save.busy ? 'Checking…' : 'Start sending'}
          </Button>
          {current && (
            <Button variant="ghost" onClick={onCancel}>
              Cancel
            </Button>
          )}
        </div>
        <FormError>{save.error}</FormError>
      </form>
    </Setting>
  )
}
