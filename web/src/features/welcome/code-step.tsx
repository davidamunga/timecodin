import { useQuery } from '@tanstack/react-query'
import { Button } from '@/components/base/buttons/button'
import { accountQuery } from '../../lib/queries'
import { Waiting } from './waiting'

type Props = { active: boolean; releases: string; onDone: () => void }

/** Step 3: proof that it works, from the person's own editor. */
export function CodeStep({ active, releases, onDone }: Props) {
  const { data: account } = useQuery(accountQuery)
  const pending = account?.email.pending
  return (
    <>
      {active ? (
        <Button onClick={onDone}>Open TimeCodin</Button>
      ) : (
        <>
          <ol className="wizard-list">
            <li>If your editor was open, restart it.</li>
            <li>Open a project, change a file and save it.</li>
          </ol>
          <Waiting>Waiting for your first activity. It takes a few seconds.</Waiting>
          <details className="wizard-more">
            <summary>Nothing happens?</summary>
            <p>
              Your editor needs the TimeCodin extension.{' '}
              <a href="vscode:extension/damunga.timecodin">Add it to VS Code</a>, or for Cursor, Windsurf and VSCodium{' '}
              <a href={releases} target="_blank" rel="noreferrer">
                download timecodin-vscode.vsix
              </a>{' '}
              and pick “Install from VSIX” in the Extensions menu.
            </p>
          </details>
          <Button variant="ghost" onClick={onDone}>
            I’ll do this later
          </Button>
        </>
      )}
      {pending && (
        <p className="muted small text-center">
          We sent a link to <b>{pending}</b>. Open it to confirm that it’s yours.
        </p>
      )}
    </>
  )
}
