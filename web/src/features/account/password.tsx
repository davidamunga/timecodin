import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { FormError, FormNote } from '../../components/ui/feedback'
import { SecretField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { accountQuery } from '../../lib/queries'

export function ChangePassword({ hasPassword }: { hasPassword: boolean }) {
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const save = useAction(() => api.changePassword(current, next), {
    onSuccess: () => {
      setCurrent('')
      setNext('')
    },
    refresh: [accountQuery.queryKey],
  })
  const short = next.length > 0 && next.length < 8
  return (
    <Setting
      title={hasPassword ? 'Password' : 'Set a password'}
      about={
        hasPassword
          ? 'Changing it signs you out on every other device.'
          : 'This account signs in with its API key. Add a password to sign in with your username instead.'
      }
    >
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          save.run()
        }}
      >
        {hasPassword && <SecretField label="Current password" value={current} onChange={setCurrent} />}
        <SecretField
          label="New password"
          value={next}
          onChange={setNext}
          autoComplete="new-password"
          hint={short && 'At least 8 characters.'}
        />
        <div className="actions">
          <Button
            type="submit"
            variant="secondary"
            disabled={save.busy || next.length < 8 || (hasPassword && !current)}
          >
            {save.busy ? 'Saving…' : hasPassword ? 'Change password' : 'Set password'}
          </Button>
          <FormNote>{save.done && 'Saved.'}</FormNote>
        </div>
        <FormError>{save.error}</FormError>
      </form>
    </Setting>
  )
}
