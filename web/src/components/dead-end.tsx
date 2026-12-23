import type { ErrorComponentProps } from '@tanstack/react-router'
import { type ReactNode, use } from 'react'
import { Button } from '@/components/base/buttons/button'
import { InShell } from '../features/shell/in-shell'
import { useTitle } from '../hooks/use-title'
import { AuthPage } from './ui/auth-page'
import { RouterButton } from './ui/router-button'

/** Any address without a page. */
export function NotFound() {
  return (
    <DeadEnd title="This page doesn’t exist" about="The link may be old, or have a typo.">
      <RouterButton to="/">Go to TimeCodin</RouterButton>
    </DeadEnd>
  )
}

/** A page that failed. Loading it again also gets the newest version, which
 * helps when this one was open during an update. */
export function Crashed({ error }: Pick<ErrorComponentProps, 'error'>) {
  const offline = error instanceof TypeError && /fetch|load failed|network/i.test(error.message)
  return (
    <DeadEnd
      title={offline ? 'Can’t reach the server' : 'Something went wrong'}
      about={
        offline
          ? 'Check your connection, then try again.'
          : 'This page stopped working. Your recorded time is safe. If it happens again, tell whoever runs this server.'
      }
    >
      <Button onClick={() => window.location.reload()}>Try again</Button>
      <RouterButton to="/" reloadDocument variant="secondary">
        Go to TimeCodin
      </RouterButton>
    </DeadEnd>
  )
}

function DeadEnd({ title, about, children }: { title: string; about: string; children: ReactNode }) {
  useTitle(title)
  const actions = <div className="flex flex-wrap justify-center gap-2.5">{children}</div>
  if (!use(InShell)) {
    return (
      <AuthPage title={title} intro={<p>{about}</p>}>
        {actions}
      </AuthPage>
    )
  }
  return (
    <div className="page grid gap-6 pt-12">
      <div className="auth-head">
        <h1>{title}</h1>
        <p>{about}</p>
      </div>
      {actions}
    </div>
  )
}
