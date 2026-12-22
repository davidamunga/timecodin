import { createFileRoute } from '@tanstack/react-router'
import { useEffect } from 'react'
import { RouterButton } from '@/components/ui/router-button'
import { AuthPage } from '../components/ui/auth-page'
import { useAction } from '../hooks/use-action'
import { api } from '../lib/api'
import { MISSING_CODE, useLinkToken } from '../lib/link-token'
import { accountQuery } from '../lib/queries'

export const Route = createFileRoute('/verify')({ component: Verify })

function Verify() {
  const token = useLinkToken()
  const { run, data, error: failed } = useAction(api.verifyEmail, { refresh: [accountQuery.queryKey] })
  useEffect(() => {
    if (token) run(token)
  }, [token, run])

  const error = token === null ? MISSING_CODE : failed
  return (
    <AuthPage
      title={data ? 'Email confirmed' : error ? 'Couldn’t confirm it' : 'Confirming your email'}
      intro={
        data ? (
          <p role="status">
            <b>{data.email}</b> is now your account’s email. If you forget your password, a reset link can go there.
          </p>
        ) : error ? (
          <p role="alert">{error}</p>
        ) : (
          <p role="status">One moment…</p>
        )
      }
    >
      <RouterButton to="/">Go to TimeCodin</RouterButton>
    </AuthPage>
  )
}
