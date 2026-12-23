import { createFileRoute, Link } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { AuthPage } from '../components/ui/auth-page'
import { TextField } from '../components/ui/fields'
import { useAction } from '../hooks/use-action'
import { api } from '../lib/api'

export const Route = createFileRoute('/forgot')({
  loader: () => api.config(),
  component: Forgot,
})

function Forgot() {
  const { email: canEmail } = Route.useLoaderData()
  const [login, setLogin] = useState('')
  const [empty, setEmpty] = useState(false)
  const send = useAction(() => api.forgotPassword(login.trim()))

  return (
    <AuthPage
      title="Reset your password"
      intro={
        !canEmail ? (
          <p>
            This server can’t send email, so it can’t send a reset link. Ask whoever runs it to reset your password from
            the admin page.
          </p>
        ) : send.done ? (
          <p role="status">
            If that account has a confirmed email, a link is on its way. It works once, for 30 minutes. Nothing arrived?
            Check spam, or the email on your account page.
          </p>
        ) : (
          <p>Enter your username or the email you confirmed. We’ll send a link to choose a new password.</p>
        )
      }
    >
      {canEmail && !send.done && (
        <form
          className="auth-fields"
          onSubmit={(e) => {
            e.preventDefault()
            setEmpty(!login.trim())
            if (login.trim()) send.run()
          }}
        >
          <TextField
            autoFocus
            label="Username or email"
            value={login}
            onChange={setLogin}
            autoComplete="username"
            spellCheck={false}
            error={empty ? 'Enter your username or email.' : send.error}
          />
          <Button type="submit" disabled={send.busy}>
            {send.busy ? 'Sending…' : 'Send the link'}
          </Button>
        </form>
      )}
      <p className="auth-foot muted small">
        <Link to="/login">Back to sign in</Link>
      </p>
    </AuthPage>
  )
}
