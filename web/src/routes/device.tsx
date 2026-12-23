import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { RouterButton } from '@/components/ui/router-button'
import { AuthPage } from '../components/ui/auth-page'
import { FormError } from '../components/ui/feedback'
import { TextField } from '../components/ui/fields'
import { useAction } from '../hooks/use-action'
import { api, type DeviceLogin } from '../lib/api'
import { errorMessage } from '../lib/errors'
import { deviceQuery, meQuery, setupQuery } from '../lib/queries'
import { requireUser } from '../lib/session'

export const Route = createFileRoute('/device')({
  validateSearch: (s: Record<string, unknown>): { code?: string } => ({
    code: typeof s.code === 'string' ? s.code : undefined,
  }),
  // Approving needs a browser sign-in; come back here after it.
  beforeLoad: ({ location }) => requireUser(location.href),
  component: Device,
})

const minutesAgo = (t: number) => {
  const m = Math.round((Date.now() / 1000 - t) / 60)
  return m < 1 ? 'just now' : m === 1 ? 'a minute ago' : `${m} minutes ago`
}

function Device() {
  const [code, setCode] = useState(Route.useSearch().code ?? '')
  const q = useQuery(deviceQuery(code))
  if (q.data) return <Approve device={q.data} />
  return (
    <EnterCode
      initial={code}
      busy={q.isFetching}
      error={q.error && !q.isFetching ? errorMessage(q.error) : null}
      onCode={(c) => (c === code ? q.refetch() : setCode(c))}
    />
  )
}

function EnterCode({
  initial,
  busy,
  error,
  onCode,
}: {
  initial: string
  busy: boolean
  error: string | null
  onCode: (code: string) => void
}) {
  const [text, setText] = useState(initial)
  return (
    <AuthPage
      wide
      title="Connect a computer"
      intro={
        <p>
          Enter the code that <code>timecodin login</code> shows.
        </p>
      }
    >
      <form
        className="auth-fields"
        onSubmit={(e) => {
          e.preventDefault()
          onCode(text.trim())
        }}
      >
        <TextField
          label="Code"
          value={text}
          onChange={setText}
          error={error}
          placeholder="BCDF-GHJK"
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
        />
        <Button type="submit" disabled={busy || text.replace(/[^a-z]/gi, '').length !== 8}>
          {busy ? 'Checking…' : 'Continue'}
        </Button>
      </form>
      <Leave />
    </AuthPage>
  )
}

function Approve({ device }: { device: DeviceLogin }) {
  const { data: me } = useQuery(meQuery)
  const { data: setup } = useQuery(setupQuery)
  const [decided, setDecided] = useState<'allowed' | 'denied' | null>(null)
  const decide = useAction((allow: boolean) => api.decideDevice(device.user_code, allow), {
    onSuccess: (_, allow) => setDecided(allow ? 'allowed' : 'denied'),
  })
  if (decided)
    return (
      <AuthPage
        wide
        title={decided === 'allowed' ? `${device.name} is connected` : 'Sign-in denied'}
        intro={
          <p role="status">
            {decided === 'allowed'
              ? setup?.activity === false
                ? 'Your terminal finishes on its own. One step left: check that your editor’s time arrives.'
                : 'Go back to your terminal or editor; it finishes on its own. You can revoke this computer on your account page.'
              : 'That computer gets nothing. If you didn’t start it, someone may have sent you the link: you can ignore it.'}
          </p>
        }
      >
        {decided === 'allowed' && setup?.activity === false ? (
          <RouterButton to="/welcome" search={{ step: 3 }}>
            Next step
          </RouterButton>
        ) : (
          <Leave />
        )}
      </AuthPage>
    )
  return (
    <AuthPage
      wide
      title={`Allow ${device.name}?`}
      intro={
        <p>
          It will send coding time as <b>{me?.username}</b>, and can read your time in the editor. It can’t see the
          dashboard or change settings.
        </p>
      }
    >
      <dl className="demo-creds">
        <dt>Code</dt>
        <dd>
          <code>{device.user_code}</code>
        </dd>
        <dt>Started</dt>
        <dd>
          {minutesAgo(device.created_at)} from {device.ip || 'an unknown address'}
        </dd>
      </dl>
      <p className="small">
        <b>
          Only allow it if you just ran <code>timecodin login</code> yourself
        </b>{' '}
        and it shows this same code. If someone sent you this link, deny it.
      </p>
      <div className="stack">
        <Button disabled={decide.busy} onClick={() => decide.run(true)}>
          {decide.busy ? 'Please wait…' : 'Allow'}
        </Button>
        <Button variant="secondary" disabled={decide.busy} onClick={() => decide.run(false)}>
          Deny
        </Button>
      </div>
      <FormError>{decide.error}</FormError>
      <Leave />
    </AuthPage>
  )
}

const Leave = () => (
  <p className="auth-foot muted small">
    <Link to="/">Go to TimeCodin</Link>
  </p>
)
