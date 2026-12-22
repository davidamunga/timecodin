import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { FormError } from '../../components/ui/feedback'
import { TextField } from '../../components/ui/fields'
import { Segmented } from '../../components/ui/segmented'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { keys } from '../../lib/queries'

const KINDS = [
  { value: 'private', label: 'Private' },
  { value: 'public', label: 'Public' },
] as const

export function NewGroup({ org }: { org: string }) {
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [kind, setKind] = useState<'private' | 'public'>('private')
  const create = useAction(api.createGroup, {
    onSuccess: (g) => navigate({ to: '/o/$org/groups/$group', params: { org, group: g.slug } }),
    refresh: [keys.groups],
  })
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        create.run({ name, description, private: kind === 'private' })
      }}
    >
      <div className="inline-form new-group">
        <TextField label="New group" placeholder="Night shift" maxLength={50} value={name} onChange={setName} />
        <TextField
          label="What it’s for"
          placeholder="Optional"
          maxLength={200}
          value={description}
          onChange={setDescription}
        />
        <Segmented label="Who can join" value={kind} onChange={setKind} options={KINDS} />
        <Button type="submit" disabled={create.busy || name.trim().length < 2}>
          Create group
        </Button>
      </div>
      <p className="muted small new-group-note">
        {kind === 'private'
          ? 'Only its members can see it. People join through a link you send them.'
          : 'Everyone signed in here can find it, see who is in it, and join.'}
      </p>
      <FormError>{create.error}</FormError>
    </form>
  )
}
