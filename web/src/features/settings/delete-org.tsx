import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { FormError } from '../../components/ui/feedback'
import { TextField } from '../../components/ui/fields'
import { useAction } from '../../hooks/use-action'
import { api, type OrgListItem } from '../../lib/api'
import { dropOrgCollections } from '../../lib/collections'
import { orgsQuery } from '../../lib/queries'
import { queryClient } from '../../lib/query'

export function DeleteOrg({ org }: { org: OrgListItem }) {
  const navigate = useNavigate()
  const [typed, setTyped] = useState('')
  const remove = useAction(() => api.deleteOrg(org.slug), {
    onSuccess: async () => {
      dropOrgCollections(org.slug)
      // Leave first: this page can't draw an organization that is gone.
      await queryClient.invalidateQueries({ queryKey: orgsQuery.queryKey, refetchType: 'none' })
      await navigate({ to: '/' })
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
      <h2>Delete {org.name}</h2>
      <p className="small">
        Removes the organization, its teams and folders. Members keep their own time in their personal workspaces. This
        cannot be undone.
      </p>
      <TextField
        label={
          <>
            Type <code>{org.slug}</code> to confirm
          </>
        }
        autoComplete="off"
        spellCheck={false}
        value={typed}
        onChange={setTyped}
      />
      <div className="actions">
        <Button type="submit" variant="danger" disabled={typed !== org.slug || remove.busy}>
          Delete organization
        </Button>
        <FormError>{remove.error}</FormError>
      </div>
    </form>
  )
}
