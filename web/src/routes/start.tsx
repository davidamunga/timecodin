import { useQueryClient } from '@tanstack/react-query'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useEffect } from 'react'
import { RouterButton } from '@/components/ui/router-button'
import { AuthPage } from '../components/ui/auth-page'
import { useAction } from '../hooks/use-action'
import { api } from '../lib/api'
import { useLinkToken } from '../lib/link-token'

/** Where the link a new server prints leads: signs in, then on to the wizard. */
export const Route = createFileRoute('/start')({ component: Start })

function Start() {
  const token = useLinkToken()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const { run, error: failed } = useAction(api.firstVisit, {
    onSuccess: (r) => {
      qc.clear() // nothing cached from before signing in
      return r.challenge
        ? navigate({ to: '/login', search: { challenge: r.challenge }, replace: true })
        : navigate({ to: '/welcome', replace: true })
    },
  })
  useEffect(() => {
    if (token) run(token)
  }, [token, run])

  const error =
    token === null ? 'This link is missing its code. Copy all of it from where you started the server.' : failed
  return (
    <AuthPage
      title={error ? 'This link doesn’t work' : 'Signing you in'}
      intro={error ? <p role="alert">{error}</p> : <p role="status">One moment…</p>}
    >
      {error && <RouterButton to="/">Go to TimeCodin</RouterButton>}
    </AuthPage>
  )
}
