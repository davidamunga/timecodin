import { useStore } from '@tanstack/react-store'
import { Button } from '@/components/base/buttons/button'
import { InstallCommand } from '../../components/connect'
import { CopyLine } from '../../components/copy-line'
import { ui } from '../../lib/store'
import { Waiting } from './waiting'

/** Step 2: the one command. The wizard moves on when the computer appears. */
export function ConnectStep({ connected, onLater }: { connected: boolean; onLater: () => void }) {
  const key = useStore(ui, (s) => s.freshKey)
  return (
    <>
      <InstallCommand />
      <p className="muted small sm:hidden">
        On your phone? Sign in at {window.location.host} on the computer you code on. This will be waiting there.
      </p>
      <Waiting done={connected}>
        {connected ? 'Your computer is connected.' : 'Waiting for your computer. This page moves on by itself.'}
      </Waiting>
      {key && (
        <details className="wizard-more">
          <summary>Using a WakaTime plugin instead?</summary>
          <p className="muted small">
            Give it this account key. <strong>It is shown only now.</strong>
          </p>
          <CopyLine label="Account API key" text={key} />
        </details>
      )}
      <Button variant="ghost" onClick={onLater}>
        I’ll do this later
      </Button>
    </>
  )
}
