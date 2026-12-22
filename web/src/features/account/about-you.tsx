import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { PersonAvatar } from '../../components/person-avatar'
import { FormError, FormNote, LoadError } from '../../components/ui/feedback'
import { CheckField, SelectField, TextField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api, type Me, type Profile } from '../../lib/api'
import { countries } from '../../lib/countries'
import { keys, meQuery, profileQuery } from '../../lib/queries'

const NONE = 'none'

/** What others read beside your username, wherever they can see you. */
export function AboutYou({ me }: { me: Me }) {
  const q = useQuery(profileQuery)
  if (q.isError) return <LoadError what="your profile" error={q.error} onRetry={q.refetch} />
  if (!q.data) return null
  return (
    <>
      <Picture me={me} plain={q.data.plain_picture} />
      <Details profile={q.data} />
    </>
  )
}

function useSaveProfile() {
  const qc = useQueryClient()
  return useAction(api.setProfile, {
    onSuccess: (p) => qc.setQueryData(profileQuery.queryKey, p),
    refresh: [meQuery.queryKey, keys.leaderboard, keys.groups, keys.public],
  })
}

function Picture({ me, plain }: { me: Me; plain: boolean }) {
  const save = useSaveProfile()
  const fromSignIn = !!me.avatar || plain
  return (
    <Setting
      title="Picture"
      about={
        fromSignIn
          ? 'Copied from the account you sign in with, about once a day.'
          : 'Drawn from your username. Sign in with a connected account, such as GitHub, to use its picture.'
      }
    >
      <PersonAvatar username={me.username} version={me.avatar} className="size-16" />
      {fromSignIn && (
        <CheckField checked={plain} onChange={(v) => save.run({ plain_picture: v })}>
          Use the drawn one instead
        </CheckField>
      )}
      <FormError>{save.error}</FormError>
    </Setting>
  )
}

function Details({ profile }: { profile: Profile }) {
  const [name, setName] = useState(profile.display_name)
  const [bio, setBio] = useState(profile.bio)
  const [country, setCountry] = useState(profile.country || NONE)
  const save = useSaveProfile()
  return (
    <Setting
      title="About you"
      about="Shown on your public page, the leaderboard and in your groups, if you use them. All of it is optional."
    >
      <form
        className="grid gap-3"
        onSubmit={(e) => {
          e.preventDefault()
          save.run({ display_name: name, bio, country: country === NONE ? '' : country })
        }}
      >
        <TextField label="Name" maxLength={40} autoComplete="name" value={name} onChange={setName} />
        <TextField label="Introduction" maxLength={160} value={bio} onChange={setBio} />
        <SelectField
          label="Country"
          value={country}
          onChange={setCountry}
          options={[{ value: NONE, label: 'Rather not say' }, ...countries]}
        />
        <div>
          <Button type="submit" variant="secondary" disabled={save.busy}>
            Save
          </Button>
        </div>
        <FormError>{save.error}</FormError>
        <FormNote>{save.done && 'Saved'}</FormNote>
      </form>
    </Setting>
  )
}
