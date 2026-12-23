import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { FormSkeleton } from '../../components/loading'
import { CountryField } from '../../components/ui/country-field'
import { FormError, LoadError } from '../../components/ui/feedback'
import { CheckField, SecretField, TextField } from '../../components/ui/fields'
import { useAction } from '../../hooks/use-action'
import { type AccountEmail, api, type Me, type OwnProfile } from '../../lib/api'
import { guessCountry } from '../../lib/countries'
import { accountQuery, configQuery, identitiesQuery, passkeysQuery, profileQuery } from '../../lib/queries'
import { profileViews } from '../account/use-save-profile'

type Ask = {
  me: Me
  profile: OwnProfile
  /** Whether anyone can sign up here. */
  open: boolean
  /** The account has no password or other way to sign in yet. */
  locked: boolean
  /** Where an address can be given; nothing when the server sends no email. */
  email?: AccountEmail
}
type Next = { onNext: () => void }

/** Step 1: who they are, and a way back in for an account that has none. */
export function AboutStep({ me, onNext }: { me: Me } & Next) {
  const account = useQuery(accountQuery)
  const profile = useQuery(profileQuery)
  const config = useQuery(configQuery)
  const identities = useQuery(identitiesQuery)
  const passkeys = useQuery(passkeysQuery)
  const failed = [account, profile, config, identities, passkeys].find((q) => q.isError)
  if (failed) return <LoadError what="your account" error={failed.error} onRetry={failed.refetch} />
  if (!account.data || !profile.data || !config.data || !identities.data || !passkeys.data)
    return <FormSkeleton label="Loading your account" />
  return (
    <AboutForm
      me={me}
      profile={profile.data}
      open={config.data.signup}
      locked={!account.data.has_password && identities.data.data.length === 0 && passkeys.data.length === 0}
      email={account.data.can_email ? account.data.email : undefined}
      onNext={onNext}
    />
  )
}

function AboutForm({ me, profile, open, locked, email, onNext }: Ask & Next) {
  const qc = useQueryClient()
  const [password, setPassword] = useState('')
  const [name, setName] = useState(profile.display_name)
  const [country, setCountry] = useState(() => profile.country || guessCountry() || '')
  const [address, setAddress] = useState('')
  const [board, setBoard] = useState(profile.leaderboard)
  const [short, setShort] = useState(false)
  const asksEmail = !!email && !email.email && !email.pending
  // On a server for one there is nobody to be ranked with.
  const asksBoard = open && !profile.off_leaderboard && !profile.leaderboard

  const save = useAction(
    async () => {
      // What worked is read again at once, so that trying again leaves it out.
      if (locked) {
        await api.changePassword('', password)
        await qc.invalidateQueries({ queryKey: accountQuery.queryKey })
      }
      const next = await api.setProfile({
        display_name: name.trim(),
        country,
        ...(asksBoard && board && { public: true, leaderboard: true }),
      })
      qc.setQueryData(profileQuery.queryKey, next)
      if (asksEmail && address.trim()) await api.setEmail(address.trim())
    },
    { onSuccess: onNext, refresh: [accountQuery.queryKey, ...profileViews] },
  )

  return (
    <form
      noValidate
      className="auth-fields"
      onSubmit={(e) => {
        e.preventDefault()
        const tooShort = locked && password.length < 8
        setShort(tooShort)
        if (!tooShort) save.run()
      }}
    >
      {locked && (
        <>
          {/* So that a password manager saves the name with the password. */}
          <input type="text" name="username" autoComplete="username" value={me.username} readOnly hidden />
          <SecretField
            label="Choose a password"
            autoComplete="new-password"
            value={password}
            onChange={setPassword}
            error={short && password.length < 8 && 'At least 8 characters.'}
            hint={`You sign in as ${me.username}.`}
          />
        </>
      )}
      <TextField
        label="Your name (optional)"
        maxLength={40}
        autoComplete="name"
        value={name}
        onChange={setName}
        placeholder={me.username}
      />
      <CountryField label="Country" none="Rather not say" value={country} onChange={(code) => setCountry(code ?? '')} />
      {asksEmail && (
        <TextField
          label="Email (optional)"
          type="email"
          autoComplete="email"
          value={address}
          onChange={setAddress}
          hint="To get back in if you forget your password. Nobody else sees it."
        />
      )}
      {asksBoard && (
        <CheckField checked={board} onChange={setBoard}>
          Put me on the leaderboard. Anyone can then see my name, picture, country, coding time and top languages.
        </CheckField>
      )}
      <FormError>{save.error}</FormError>
      <div className="stack">
        <Button type="submit" disabled={save.busy}>
          {save.busy ? 'Saving…' : 'Continue'}
        </Button>
        <Button variant="ghost" disabled={save.busy} onClick={onNext}>
          Skip this step
        </Button>
      </div>
    </form>
  )
}
