import { Button } from '@/components/base/buttons/button'
import { InstallCommand } from '../../components/connect'
import { CopyLine } from '../../components/copy-line'
import { AuthPage } from '../../components/ui/auth-page'

/** After signing up: how to connect, and the account key, shown once. */
export function KeyReveal({ apiKey, onDone }: { apiKey: string; onDone: () => void }) {
  return (
    <AuthPage wide title="Connect your computer">
      <p>Do this on the computer you code on, now or later: the command is on your overview too.</p>
      <InstallCommand />
      <p className="muted small">
        Using a WakaTime plugin instead? It needs your account key. <strong>It is shown only now.</strong>
      </p>
      <CopyLine label="Account API key" text={apiKey} />
      <Button onClick={onDone}>Continue</Button>
    </AuthPage>
  )
}
