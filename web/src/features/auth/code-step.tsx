import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { AuthPage } from '../../components/ui/auth-page'
import { FormError } from '../../components/ui/feedback'
import { TextField } from '../../components/ui/fields'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'

/** The second half of signing in: the code from an authenticator app, or
 * one of the recovery codes. */
export function CodeStep({
  challenge,
  onIn,
  onRestart,
}: {
  challenge: string
  onIn: () => unknown
  onRestart: () => void
}) {
  const [code, setCode] = useState('')
  const [recovery, setRecovery] = useState(false)
  const check = useAction(() => api.completeTwoFactor(challenge, code), { onSuccess: onIn })
  return (
    <AuthPage
      title="Enter your code"
      intro={
        <p>
          {recovery
            ? 'Use one of the recovery codes you saved. Each works once.'
            : 'Open your authenticator app and enter the 6-digit code for TimeCodin.'}
        </p>
      }
    >
      <form
        className="auth-fields"
        onSubmit={(e) => {
          e.preventDefault()
          check.run()
        }}
      >
        <TextField
          key={String(recovery)}
          autoFocus
          label={recovery ? 'Recovery code' : 'Code'}
          value={code}
          onChange={setCode}
          inputMode={recovery ? 'text' : 'numeric'}
          autoComplete="one-time-code"
          placeholder={recovery ? 'xxxx-xxxx-xx' : '123456'}
          className={recovery ? undefined : 'code-input'}
        />
        <FormError>{check.error}</FormError>
        <Button type="submit" disabled={check.busy || code.trim().length < 6}>
          {check.busy ? 'Checking…' : 'Sign in'}
        </Button>
      </form>
      <p className="small muted text-center">
        <LinkButton
          variant="secondary"
          size="small"
          onClick={() => {
            setRecovery(!recovery)
            setCode('')
            check.reset()
          }}
        >
          {recovery ? 'Use the authenticator app' : 'Use a recovery code'}
        </LinkButton>
        {' · '}
        <LinkButton variant="secondary" size="small" onClick={onRestart}>
          Start over
        </LinkButton>
      </p>
    </AuthPage>
  )
}
