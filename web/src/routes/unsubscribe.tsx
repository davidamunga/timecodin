import { createFileRoute } from '@tanstack/react-router'
import { Button } from '@/components/base/buttons/button'
import { RouterButton } from '@/components/ui/router-button'
import { AuthPage } from '../components/ui/auth-page'
import { FormError } from '../components/ui/feedback'
import { useAction } from '../hooks/use-action'
import { api } from '../lib/api'
import { MISSING_CODE, useLinkToken } from '../lib/link-token'

export const Route = createFileRoute('/unsubscribe')({ component: Unsubscribe })

// Opening the link changes nothing: mail scanners open every link in an
// email. The button does it.
function Unsubscribe() {
  const key = useLinkToken()
  const stop = useAction(api.unsubscribe)
  if (stop.done)
    return (
      <AuthPage
        title="Weekly reports are off"
        intro={
          <p role="status">
            No more reports will come to this address. You can turn them back on from your account page.
          </p>
        }
      >
        <RouterButton to="/">Go to TimeCodin</RouterButton>
      </AuthPage>
    )
  return (
    <AuthPage
      title="Stop the weekly reports?"
      intro={<p>Your account and coding time stay as they are. Password resets and security notices still come.</p>}
    >
      <FormError center>{key === null ? MISSING_CODE : stop.error}</FormError>
      <Button disabled={!key || stop.busy} onClick={() => key && stop.run(key)}>
        {stop.busy ? 'Turning them off…' : 'Stop weekly reports'}
      </Button>
    </AuthPage>
  )
}
