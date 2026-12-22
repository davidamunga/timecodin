import { Button, ButtonLink } from '@/components/base/buttons/button'
import { FormError } from '../../components/ui/feedback'
import { useAction } from '../../hooks/use-action'
import { api, type Provider } from '../../lib/api'
import { passkeyMessage, signWithPasskey } from '../../lib/passkey'

/** Ways in that aren't typed: a passkey, GitHub, Google or SSO. */
export function OutsideSignIn({
  providers,
  passkeys,
  onIn,
}: {
  providers: Provider[]
  passkeys: boolean
  onIn: () => unknown
}) {
  const passkey = useAction(
    async () => {
      const { ceremony, options } = await api.beginPasskeyLogin()
      return api.passkeyLogin(ceremony, await signWithPasskey(options))
    },
    { onSuccess: onIn, describe: passkeyMessage },
  )
  if (!providers.length && !passkeys) return null
  return (
    <div className="sso">
      {passkeys && (
        <Button variant="secondary" onClick={() => passkey.run()} disabled={passkey.busy}>
          Sign in with a passkey
        </Button>
      )}
      {providers.map((p) => (
        <ButtonLink key={p.id} variant="secondary" href={`/api/auth/oauth/${encodeURIComponent(p.id)}`}>
          Continue with {p.name}
        </ButtonLink>
      ))}
      <FormError center>{passkey.error}</FormError>
      <p className="sso-or" aria-hidden>
        <span>or</span>
      </p>
    </div>
  )
}
