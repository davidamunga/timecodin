import { useForm } from '@tanstack/react-form'
import { Link } from '@tanstack/react-router'
import { Button } from '@/components/base/buttons/button'
import { FormError } from '../../components/ui/feedback'
import { SecretField, TextField } from '../../components/ui/fields'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'

export type Mode = 'signin' | 'signup' | 'key'
/** Where signing in got to: a new account's key, a second step, or done. */
export type Outcome = { newKey: string } | { challenge: string } | 'in'

const USERNAME = /^[a-z0-9][a-z0-9-]{1,37}[a-z0-9]$/
const KEY = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
type Values = { username: string; password: string; api_key: string }

async function submit(mode: Mode, v: Values): Promise<Outcome> {
  const who = { username: v.username.trim().toLowerCase(), password: v.password }
  if (mode === 'signup') return { newKey: (await api.register(who)).api_key }
  const r = await api.login(mode === 'key' ? { api_key: v.api_key.trim() } : who)
  return r.two_factor && r.challenge ? { challenge: r.challenge } : 'in'
}

/** Username and password, or an API key. Mount it afresh for each mode. */
export function CredentialsForm({
  mode,
  canReset,
  onOutcome,
}: {
  mode: Mode
  canReset: boolean
  onOutcome: (o: Outcome) => unknown
}) {
  const enter = useAction((v: Values) => submit(mode, v), { onSuccess: onOutcome })
  const form = useForm({
    defaultValues: { username: '', password: '', api_key: '' },
    onSubmit: ({ value }) => enter.attempt(value),
  })
  const signup = mode === 'signup'

  return (
    <form
      noValidate
      className="auth-fields"
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      {mode === 'key' ? (
        <form.Field
          name="api_key"
          validators={{
            onSubmit: ({ value }) => (!KEY.test(value.trim()) ? 'Enter a valid API key (a UUID).' : undefined),
          }}
        >
          {(field) => (
            <TextField
              label="API key"
              placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
              autoComplete="off"
              spellCheck={false}
              value={field.state.value}
              onChange={field.handleChange}
              error={field.state.meta.errors[0]}
              hint={
                <>
                  The key you gave <code>timecodin login</code>. Self-hosting? It was printed when the server first
                  started.
                </>
              }
            />
          )}
        </form.Field>
      ) : (
        <>
          <form.Field
            name="username"
            validators={{
              onSubmit: ({ value }) =>
                !value.trim()
                  ? 'Enter your username'
                  : signup && !USERNAME.test(value.trim().toLowerCase())
                    ? '3–39 letters, digits or dashes; no dash at the ends.'
                    : undefined,
            }}
          >
            {(field) => (
              <TextField
                label="Username"
                autoComplete="username"
                autoCapitalize="none"
                spellCheck={false}
                value={field.state.value}
                onChange={field.handleChange}
                onBlur={field.handleBlur}
                error={field.state.meta.errors[0]}
                hint={signup && 'Also the name of your personal workspace.'}
              />
            )}
          </form.Field>
          <form.Field
            name="password"
            validators={{
              onSubmit: ({ value }) =>
                !value ? 'Enter your password' : signup && value.length < 8 ? 'At least 8 characters.' : undefined,
            }}
          >
            {(field) => (
              <div className="grid gap-1.5">
                <SecretField
                  label="Password"
                  autoComplete={signup ? 'new-password' : 'current-password'}
                  value={field.state.value}
                  onChange={field.handleChange}
                  error={field.state.meta.errors[0]}
                />
                {!signup && canReset && (
                  <Link to="/forgot" className="field-hint">
                    Forgot your password?
                  </Link>
                )}
              </div>
            )}
          </form.Field>
        </>
      )}
      <div className="grid gap-1.5">
        <Button type="submit" disabled={enter.busy}>
          {enter.busy ? 'Please wait…' : signup ? 'Create account' : 'Sign in'}
        </Button>
        {/* Under the button, in a line of its own, so the button stays where it was pressed. */}
        <div className="small min-h-[1lh] text-center">
          <FormError>{enter.error}</FormError>
        </div>
      </div>
    </form>
  )
}
