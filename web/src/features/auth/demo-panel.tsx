import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useId } from 'react'
import { Button } from '@/components/base/buttons/button'
import { FormError } from '../../components/ui/feedback'
import { useAction } from '../../hooks/use-action'
import { api, type DemoAccount } from '../../lib/api'

/** Offered when the server runs with -demo: the shared credentials, and a
 * button that signs in with them. */
export function DemoPanel({ demo }: { demo: DemoAccount }) {
  const titleId = useId()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const enter = useAction(() => api.login({ username: demo.username, password: demo.password }), {
    onSuccess: () => {
      qc.clear()
      return navigate({ to: '/o/$org', params: { org: demo.org } })
    },
  })
  return (
    <aside className="demo-panel" aria-labelledby={titleId}>
      <div>
        <h2 id={titleId}>Try the demo</h2>
        <p className="muted small">A read-only account with a year of sample data and a small team.</p>
      </div>
      <dl className="demo-creds">
        <div>
          <dt>Username</dt>
          <dd>
            <code>{demo.username}</code>
          </dd>
        </div>
        <div>
          <dt>Password</dt>
          <dd>
            <code>{demo.password}</code>
          </dd>
        </div>
      </dl>
      <FormError>{enter.error}</FormError>
      <Button variant="secondary" disabled={enter.busy} onClick={() => enter.run()}>
        {enter.busy ? 'Signing in…' : 'Sign in as demo'}
      </Button>
    </aside>
  )
}
