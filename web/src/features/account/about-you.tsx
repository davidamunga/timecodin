import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { CountryField } from '../../components/ui/country-field'
import { FormError, FormNote, LoadError } from '../../components/ui/feedback'
import { TextField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import type { Me, OwnProfile, Profile } from '../../lib/api'
import { profileQuery } from '../../lib/queries'
import { Picture } from './picture'
import { useSaveProfile } from './use-save-profile'

const BLANK: OwnProfile = {
  public: false,
  show_projects: false,
  display_name: '',
  bio: '',
  country: '',
  leaderboard: false,
  plain_picture: false,
  hireable: false,
  off_leaderboard: false,
  own_picture: false,
}

/** What others read beside your username, wherever they can see you. */
export function AboutYou({ me }: { me: Me }) {
  const q = useQuery(profileQuery)
  if (q.isError) return <LoadError what="your profile" error={q.error} onRetry={q.refetch} />
  // The same form, empty and switched off, until what they wrote is here.
  const profile = q.data ?? BLANK
  return (
    <fieldset className="contents" disabled={!q.data}>
      <Picture me={me} profile={profile} />
      <Details key={q.data ? 'theirs' : 'blank'} profile={profile} />
    </fieldset>
  )
}

function Details({ profile }: { profile: Profile }) {
  const [name, setName] = useState(profile.display_name)
  const [bio, setBio] = useState(profile.bio)
  const [country, setCountry] = useState(profile.country)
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
          save.run({ display_name: name, bio, country })
        }}
      >
        <TextField label="Name" maxLength={40} autoComplete="name" value={name} onChange={setName} />
        <TextField label="Introduction" maxLength={160} value={bio} onChange={setBio} />
        <CountryField
          label="Country"
          none="Rather not say"
          value={country}
          onChange={(code) => setCountry(code ?? '')}
        />
        <div className="actions">
          <Button type="submit" variant="secondary" disabled={save.busy}>
            Save
          </Button>
          <FormError>{save.error}</FormError>
          <FormNote>{save.done && 'Saved'}</FormNote>
        </div>
      </form>
    </Setting>
  )
}
