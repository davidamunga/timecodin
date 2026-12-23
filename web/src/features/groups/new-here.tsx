import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { RouterButton } from '@/components/ui/router-button'
import { configQuery } from '../../lib/queries'

/** The way in for someone not signed in: a button, and how to get from here
 * to their first coding time in a group. */
export function NewHere({ next, action, signIn }: { next: string; action: string; signIn: string }) {
  const { data: config } = useQuery(configQuery)
  if (!config) return null
  if (!config.signup)
    return (
      <div className="invite-actions">
        <RouterButton to="/login" search={{ next }}>
          {signIn}
        </RouterButton>
      </div>
    )
  const outside = config.providers.map((p) => p.name)
  return (
    <>
      <div className="invite-actions">
        <RouterButton to="/login" search={{ next, signup: true }}>
          {action}
        </RouterButton>
        <RouterButton to="/login" search={{ next }} variant="ghost">
          I have an account
        </RouterButton>
      </div>
      <section className="invite-steps" aria-label="How it works">
        <p>TimeCodin records your coding time from the editor you already use, so you can see where you stand.</p>
        <ol>
          <Step n={1} title="Create your account">
            {outside.length > 0
              ? `Use ${outside.join(', ')} or a username and password.`
              : 'A username and password is all it takes.'}
          </Step>
          <Step n={2} title="Connect your editor">
            One command sets up VS Code, Cursor, Windsurf and VSCodium. WakaTime plugins for other editors work too.
          </Step>
          <Step n={3} title="Write some code">
            Your time shows up in the group by itself.
          </Step>
        </ol>
      </section>
    </>
  )
}

function Step({ n, title, children }: { n: number; title: string; children: ReactNode }) {
  return (
    <li className="connect-step">
      <span className="connect-mark num" aria-hidden>
        {n}
      </span>
      <div>
        <h2>{title}</h2>
        <p>{children}</p>
      </div>
    </li>
  )
}
