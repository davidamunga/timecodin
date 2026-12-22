import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { FormError } from '../../components/ui/feedback'
import { SelectField } from '../../components/ui/fields'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { countries } from '../../lib/countries'
import { keys, profileQuery } from '../../lib/queries'
import { GetCounted } from './get-counted'

const NONE = 'none'

/** For someone not on the leaderboard: what joining shows, and the button. from is
 * the country whose leaderboard brought them here. */
export function JoinBoard({ org, from }: { org: string; from?: string }) {
  const qc = useQueryClient()
  const { data: p } = useQuery(profileQuery)
  const [picked, setPicked] = useState<string>()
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
  const country = picked ?? (p.country || from || NONE)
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
        <SelectField
          label="Your country"
          value={country}
          onChange={setPicked}
          options={[{ value: NONE, label: 'Rather not say' }, ...countries]}
        />
        <Button
          disabled={join.busy}
          onClick={() => join.run({ public: true, leaderboard: true, country: country === NONE ? '' : country })}
        >
          Join the leaderboard
        </Button>
      </div>
      <FormError>{join.error}</FormError>
    </section>
  )
}
