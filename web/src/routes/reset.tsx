import { useQuery } from '@tanstack/react-query'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { RouterButton } from '@/components/ui/router-button'
import { AuthPage } from '../components/ui/auth-page'
import { FormError, LoadError } from '../components/ui/feedback'
import { SecretField } from '../components/ui/fields'
import { useAction } from '../hooks/use-action'
import { ApiError, api } from '../lib/api'
import { useLinkToken } from '../lib/link-token'
import { resetQuery } from '../lib/queries'

export const Route = createFileRoute('/reset')({ component: Reset })

function Reset() {
  const token = useLinkToken()
  const q = useQuery(resetQuery(token))
  if (token === null || q.error instanceof ApiError)
    return (
      <AuthPage
        title="This link doesn’t work"
        intro={<p>It has expired or was already used. Reset links work once, for 30 minutes.</p>}
      >
        <RouterButton to="/forgot">Send a new link</RouterButton>
      </AuthPage>
    )
  if (q.isError)
    return (
      <AuthPage title="Reset your password">
        <LoadError what="this link" error={q.error} onRetry={q.refetch} />
      </AuthPage>
    )
  if (!token || !q.data)
    return (
      <AuthPage>
        <p className="muted" role="status">
          Checking the link…
        </p>
      </AuthPage>
    )
  return <NewPassword token={token} username={q.data.username} />
}

function NewPassword({ token, username }: { token: string; username: string }) {
  const navigate = useNavigate()
  const [password, setPassword] = useState('')
  const [again, setAgain] = useState('')
  const [problem, setProblem] = useState<string | null>(null)
  const save = useAction(() => api.resetPassword(token, password), {
    onSuccess: () => navigate({ to: '/login', search: { reset: true } }),
  })
  return (
    <AuthPage
      title={`New password for ${username}`}
      intro={<p>Every device signed in to this account will be signed out. Two-step sign-in, if it’s on, stays on.</p>}
    >
      <form
        className="auth-fields"
        onSubmit={(e) => {
          e.preventDefault()
          const wrong =
            password.length < 8
              ? 'At least 8 characters.'
              : password !== again
                ? 'The two passwords don’t match.'
                : null
          setProblem(wrong)
          if (!wrong) save.run()
        }}
      >
        {/* Lets password managers save the new password for the right account. */}
        <input type="text" name="username" autoComplete="username" value={username} readOnly hidden />
        <SecretField
          autoFocus
          label="New password"
          value={password}
          onChange={setPassword}
          autoComplete="new-password"
        />
        <SecretField label="Type it again" value={again} onChange={setAgain} autoComplete="new-password" />
        <FormError>{problem ?? save.error}</FormError>
        <Button type="submit" disabled={save.busy}>
          {save.busy ? 'Saving…' : 'Set the password'}
        </Button>
      </form>
    </AuthPage>
  )
}
