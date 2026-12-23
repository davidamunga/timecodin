import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { FormError } from '../../components/ui/feedback'
import { SecretField, TextField } from '../../components/ui/fields'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'

export function DeleteAccount({ username, hasPassword }: { username: string; hasPassword: boolean }) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [typed, setTyped] = useState('')
  const [password, setPassword] = useState('')
  const remove = useAction(() => api.deleteAccount(password, typed), {
    onSuccess: async () => {
      qc.clear()
      await navigate({ to: '/login' })
    },
  })
  return (
    <form
      className="danger-zone"
      onSubmit={(e) => {
        e.preventDefault()
        remove.run()
      }}
    >
      <h2>Delete account</h2>
      <p className="small">
        Removes your account, your personal workspace and all your recorded time, and takes you off every organization.
        If you are the only owner of an organization, hand it over or delete it first. This cannot be undone.
      </p>
      <TextField
        label={
          <>
            Type <code>{username}</code> to confirm
          </>
        }
        value={typed}
        onChange={setTyped}
        autoComplete="off"
        spellCheck={false}
      />
      {hasPassword && <SecretField label="Current password" value={password} onChange={setPassword} />}
      <div className="actions">
        <Button
          type="submit"
          variant="danger"
          disabled={typed !== username || (hasPassword && !password) || remove.busy}
        >
          {remove.busy ? 'Deleting…' : 'Delete account'}
        </Button>
        <FormError>{remove.error}</FormError>
      </div>
    </form>
  )
}
