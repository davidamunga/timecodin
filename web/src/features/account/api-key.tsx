import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { CopyLine } from '../../components/copy-line'
import { FormError } from '../../components/ui/feedback'
import { SecretField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'

type Stage = { at: 'idle' } | { at: 'confirm' } | { at: 'made'; key: string }

/** The key is stored hashed, so it cannot be shown again: replacing it is the
 * way to recover a lost key or retire a leaked one. */
export function ApiKey({ hasPassword }: { hasPassword: boolean }) {
  const [stage, setStage] = useState<Stage>({ at: 'idle' })
  const idle = () => setStage({ at: 'idle' })
  return (
    <Setting
      title="Account API key"
      about={
        <p>
          For WakaTime plugins and anything else you set up by hand. <code>timecodin login</code> doesn’t need it: it
          signs in through the browser and gets a key of its own. This key is stored hashed and can’t be shown again; if
          you lost it, or it leaked, make a new one. The old key stops working straight away.
        </p>
      }
    >
      {stage.at === 'idle' && (
        <Button variant="secondary" className="self-start" onClick={() => setStage({ at: 'confirm' })}>
          Make a new key
        </Button>
      )}
      {stage.at === 'confirm' && (
        <ReplaceKey hasPassword={hasPassword} onMade={(key) => setStage({ at: 'made', key })} onCancel={idle} />
      )}
      {stage.at === 'made' && <NewKey apiKey={stage.key} onDone={idle} />}
    </Setting>
  )
}

function ReplaceKey({
  hasPassword,
  onMade,
  onCancel,
}: {
  hasPassword: boolean
  onMade: (key: string) => void
  onCancel: () => void
}) {
  const [password, setPassword] = useState('')
  const replace = useAction(() => api.rotateKey(password), { onSuccess: (r) => onMade(r.api_key) })
  return (
    <form
      className="stack"
      onSubmit={(e) => {
        e.preventDefault()
        replace.run()
      }}
    >
      {hasPassword && <SecretField label="Current password" value={password} onChange={setPassword} />}
      <div className="actions">
        <Button type="submit" disabled={replace.busy || (hasPassword && !password)}>
          {replace.busy ? 'Replacing…' : 'Replace key'}
        </Button>
        <Button variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
      <FormError>{replace.error}</FormError>
    </form>
  )
}

function NewKey({ apiKey, onDone }: { apiKey: string; onDone: () => void }) {
  return (
    <div className="stack">
      <span className="label">New key. To use it with timecodin, run this and paste the key when it asks:</span>
      <CopyLine label="Command" text={`timecodin login -server ${window.location.origin} -paste`} />
      <CopyLine label="New API key" text={apiKey} />
      <p className="role-note">This is the only time it is shown.</p>
      <Button variant="ghost" className="self-start" onClick={onDone}>
        Done
      </Button>
    </div>
  )
}
