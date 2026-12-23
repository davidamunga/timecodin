import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { CountryField } from '../../components/ui/country-field'
import { FormError } from '../../components/ui/feedback'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { guessCountry } from '../../lib/countries'
import { keys, profileQuery } from '../../lib/queries'
import { GetCounted } from './get-counted'

/** For someone not on the leaderboard: what joining shows, and the button. from is
 * the country whose leaderboard brought them here; without one, their clock suggests it. */
export function JoinBoard({ org, from }: { org: string; from?: string }) {
  const qc = useQueryClient()
  const { data: p } = useQuery(profileQuery)
  const [picked, setPicked] = useState<string>()
  const [suggested] = useState(() => guessCountry())
  const join = useAction(api.setProfile, {
    onSuccess: (next) => qc.setQueryData(profileQuery.queryKey, next),
    refresh: [keys.leaderboard, keys.groups, keys.public],
  })
  if (!p) return null
  if (p.off_leaderboard) return <p className="role-note">The server’s admin keeps this account off the leaderboard.</p>
  if (p.leaderboard)
    return (
      <>
        {join.done && (
          <p className="role-note" role="status">
            You’re on the leaderboard. You appear in a period once you have coded in it.
          </p>
        )}
        <GetCounted place="the leaderboard" />
      </>
    )
  const country = picked ?? (p.country || from || suggested || '')
  return (
    <section className="join-board" aria-label="Join the leaderboard">
      <p>
        You’re not on the leaderboard. Joining {p.public ? '' : 'turns on your public page and '}shows anyone your name,
        picture, country, coding time and top languages. You can leave at any time in{' '}
        <Link to="/o/$org/account" params={{ org }}>
          your account
        </Link>
        .
      </p>
      <div className="inline-form">
        <CountryField
          label="Your country"
          none="Rather not say"
          value={country}
          onChange={(code) => setPicked(code ?? '')}
        />
        <Button disabled={join.busy} onClick={() => join.run({ public: true, leaderboard: true, country })}>
          Join the leaderboard
        </Button>
      </div>
      <FormError>{join.error}</FormError>
    </section>
  )
}
