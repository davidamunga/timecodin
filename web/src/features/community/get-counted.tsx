import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { InstallCommand } from '../../components/connect'
import { keys, setupQuery } from '../../lib/queries'

/** For someone who joined before installing anything: the one command that
 * gets their time counted. It goes away when their first activity arrives. */
export function GetCounted({ place }: { place: string }) {
  const qc = useQueryClient()
  const { data } = useQuery({
    ...setupQuery,
    refetchInterval: (q) => (q.state.data?.activity ? false : 5000),
  })
  const active = data?.activity
  const [waited, setWaited] = useState(false)
  if (data && !active && !waited) setWaited(true)

  // The first activity adds up to nothing yet, so keep looking for a while.
  useEffect(() => {
    if (!active || !waited) return
    const look = () => {
      qc.invalidateQueries({ queryKey: keys.groups })
      qc.invalidateQueries({ queryKey: keys.leaderboard })
    }
    look()
    const t = setInterval(look, 30_000)
    return () => clearInterval(t)
  }, [active, waited, qc])

  if (!data) return null
  if (active)
    return waited ? (
      <p className="role-note" role="status">
        Your first activity arrived. Your time shows up here after a few minutes of coding.
      </p>
    ) : null
  const connected = data.computers > 0
  return (
    <section className="get-counted" aria-label="Start tracking your time">
      <h2>{connected ? 'Your computer is connected' : 'You’re in. Now get your time counted'}</h2>
      <p role="status">
        {connected
          ? `Open your editor and change a file. Your time shows up in ${place} after a few minutes of coding.`
          : `Run this on the computer you code on, and your time shows up in ${place}.`}
      </p>
      {!connected && (
        <>
          <InstallCommand />
          <p className="muted small sm:hidden">
            On your phone? Sign in at {window.location.host} on that computer. This will be waiting there.
          </p>
        </>
      )}
    </section>
  )
}
