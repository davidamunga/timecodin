import { useEffect, useState, type ReactNode } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Check } from 'lucide-react'
import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import { CopyLine } from './CopyLine'
import { api } from '../lib/api'

type System = 'unix' | 'windows'

const thisSystem = (): System => (typeof navigator !== 'undefined' && /Windows/.test(navigator.userAgent) ? 'windows' : 'unix')

/** The one command that installs the program, adds the editor extension and
 * signs the computer in to this server. */
export function InstallCommand() {
  const [system, setSystem] = useState(thisSystem)
  const origin = window.location.origin
  const file = system === 'windows' ? 'install.ps1' : 'install.sh'
  return (
    <div className="install">
      <SegmentedControl aria-label="Your computer" className="segmented segmented-sm" value={system} onValueChange={(v) => v && setSystem(v as System)}>
        <SegmentedControlIndicator />
        <SegmentedControlItem value="unix">Mac or Linux</SegmentedControlItem>
        <SegmentedControlItem value="windows">Windows</SegmentedControlItem>
      </SegmentedControl>
      <CopyLine
        key={system}
        label={system === 'windows' ? 'Paste into PowerShell' : 'Paste into a terminal'}
        text={system === 'windows' ? `irm ${origin}/${file} | iex` : `curl -fsSL ${origin}/${file} | sh`}
      />
      <p className="muted small">
        It installs the <code>timecodin</code> program, adds the extension to VS Code, Cursor, Windsurf and VSCodium, then
        opens this site so you can allow the computer.{' '}
        <a href={`/${file}`} target="_blank" rel="noreferrer">
          Read the script
        </a>
      </p>
    </div>
  )
}

function Step({ n, done, now, title, children }: { n: number; done: boolean; now: boolean; title: string; children?: ReactNode }) {
  return (
    <li className="connect-step" data-done={done || undefined} aria-current={now ? 'step' : undefined}>
      <span className="connect-mark num" aria-hidden>
        {done ? <Check size={14} strokeWidth={2.5} /> : n}
      </span>
      <div>
        <h3>
          {title}
          {done && <span className="sr-only"> (done)</span>}
        </h3>
        {children}
      </div>
    </li>
  )
}

/** Takes a new person from an empty dashboard to their first recorded time,
 * ticking each step off as the server sees it happen. */
export function ConnectGuide() {
  const qc = useQueryClient()
  const q = useQuery({
    queryKey: ['setup'],
    queryFn: api.setup,
    staleTime: 0,
    refetchInterval: (q) => (q.state.data?.activity ? false : 5000),
  })
  const s = q.data
  const connected = !!s && (s.computers > 0 || s.activity)
  const active = !!s?.activity

  // Time needs two moments of activity, so the first one shows as zero.
  // Look again until there is something to show; this guide then goes away.
  useEffect(() => {
    if (!active) return
    const look = () => qc.invalidateQueries({ queryKey: ['summaries'] })
    look()
    const t = setInterval(look, 30_000)
    return () => clearInterval(t)
  }, [active, qc])

  if (!s) return q.isError ? <p className="lede">Nothing recorded yet.</p> : null
  return (
    <div className="connect">
      <h2>{active ? 'TimeCodin is getting your activity' : 'Start tracking your time'}</h2>
      <p className="lede" role="status">
        {active
          ? 'Nothing to show for this period yet. Your time appears here after a few minutes of coding.'
          : connected
            ? 'Your computer is connected. Open your editor and change a file.'
            : 'Three steps, on the computer you code on.'}
      </p>
      <ol>
        <Step n={1} done={connected} now={!connected} title="Connect your computer">
          {!connected && <InstallCommand />}
        </Step>
        <Step n={2} done={active} now={connected && !active} title="Open your editor">
          {!active && (
            <p>
              If VS Code, Cursor, Windsurf or VSCodium was open, restart it. If the extension wasn’t added for you,{' '}
              <a href={s.releases} target="_blank" rel="noreferrer">
                download timecodin-vscode.vsix
              </a>{' '}
              and pick “Install from VSIX” in the editor’s Extensions menu.
            </p>
          )}
        </Step>
        <Step n={3} done={active} now={false} title="Write some code">
          {!active && <p>This page updates by itself when your first activity arrives.</p>}
        </Step>
      </ol>
    </div>
  )
}
