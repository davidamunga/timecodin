import { useQuery } from '@tanstack/react-query'
import { createFileRoute, useNavigate, useRouter } from '@tanstack/react-router'
import { useEffect } from 'react'
import { AboutStep } from '../features/welcome/about-step'
import { CodeStep } from '../features/welcome/code-step'
import { ConnectStep } from '../features/welcome/connect-step'
import { StepPage } from '../features/welcome/step-page'
import { useTitle } from '../hooks/use-title'
import { meQuery, setupQuery } from '../lib/queries'
import { safeNext } from '../lib/safe-next'
import { requireUser } from '../lib/session'
import { rememberWelcomed } from '../lib/store'

/** The setup wizard for someone new: about them, their computer, their first
 * activity. next is where they were going before they signed up. */
export const Route = createFileRoute('/welcome')({
  validateSearch: (s: Record<string, unknown>): { step?: 2 | 3; next?: string } => ({
    step: s.step === 2 || s.step === 3 ? s.step : undefined,
    next: safeNext(s.next),
  }),
  beforeLoad: ({ location }) => requireUser(location.href),
  component: Welcome,
})

function Welcome() {
  const { step = 1, next } = Route.useSearch()
  const navigate = useNavigate({ from: Route.fullPath })
  const router = useRouter()
  const { data: me } = useQuery(meQuery)
  const { data: setup } = useQuery({
    ...setupQuery,
    staleTime: 0,
    refetchInterval: (q) => (step === 1 || q.state.data?.activity ? false : 3000),
  })
  const active = !!setup?.activity
  const connected = active || (setup?.computers ?? 0) > 0
  useTitle('Set up TimeCodin')

  // Their computer appeared, or was there already: nothing left to do here.
  useEffect(() => {
    if (step === 2 && connected) navigate({ search: { step: 3, next }, replace: true })
  }, [step, connected, next, navigate])

  if (!me || !setup) return null
  const leave = () => {
    rememberWelcomed(me.username)
    router.history.push(next ?? '/')
  }
  const done = [step > 1, connected, active]

  if (step === 1)
    return (
      <StepPage
        key="you"
        step={1}
        done={done}
        title={`Welcome, ${me.username}`}
        intro={<p>Three short steps, and your coding time counts itself.</p>}
      >
        <AboutStep me={me} onNext={() => navigate({ search: { step: connected ? 3 : 2, next } })} />
      </StepPage>
    )
  if (step === 2)
    return (
      <StepPage
        key="connect"
        step={2}
        done={done}
        title="Connect your computer"
        intro={<p>One command, on the computer you code on.</p>}
      >
        <ConnectStep onLater={leave} />
      </StepPage>
    )
  return (
    <StepPage
      key={active ? 'works' : 'code'}
      step={3}
      done={done}
      title={active ? 'It works' : 'Now write some code'}
      intro={
        <p>
          {active
            ? 'TimeCodin heard from your editor. Your time shows up after a few minutes of coding.'
            : connected
              ? 'Your computer is connected. One last check.'
              : 'Your editor sends your time as you work.'}
        </p>
      }
    >
      <CodeStep active={active} releases={setup.releases} onDone={leave} />
    </StepPage>
  )
}
