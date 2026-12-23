import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { Entry, EntryList } from '../../components/ui/entry-list'
import { FormError, FormNote } from '../../components/ui/feedback'
import { TextField } from '../../components/ui/fields'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api, type Group } from '../../lib/api'
import { ask } from '../../lib/ask'
import { keys } from '../../lib/queries'

/** The owner's settings. Key it by the group, so its fields start afresh. */
export function GroupSettings({ group, removed }: { group: Group; removed: string[] }) {
  const [name, setName] = useState(group.name)
  const [description, setDescription] = useState(group.description)
  const refresh = [keys.groups]
  const save = useAction(() => api.updateGroup(group.slug, { name, description }), { refresh })
  const hide = useAction(() => api.updateGroup(group.slug, { private: true }), { refresh })
  const allow = useAction((username: string) => api.allowInGroup(group.slug, username), { refresh })
  return (
    <>
      <Setting title="Name" about="What members, and anyone who can find the group, read.">
        <form
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            save.run()
          }}
        >
          <TextField label="Name" maxLength={50} value={name} onChange={setName} />
          <TextField label="What it’s for" maxLength={200} value={description} onChange={setDescription} />
          <div>
            <Button type="submit" variant="secondary" disabled={save.busy || name.trim().length < 2}>
              Save
            </Button>
          </div>
          <FormError>{save.error}</FormError>
          <FormNote>{save.done && 'Saved'}</FormNote>
        </form>
      </Setting>
      {!group.private && (
        <Setting
          title="Make it private"
          about="Takes it off the list, and only members can see it. It can’t be made public again."
        >
          <Button
            variant="secondary"
            disabled={hide.busy}
            onClick={async () => {
              if (
                await ask({ title: `Make ${group.name} private?`, about: 'You can’t undo this.', yes: 'Make private' })
              )
                hide.run()
            }}
          >
            Make private
          </Button>
          <FormError>{hide.error}</FormError>
        </Setting>
      )}
      {removed.length > 0 && (
        <Setting title="Removed people" about="They can’t join again unless you allow it.">
          <EntryList label="Removed people">
            {removed.map((username) => (
              <Entry key={username} title={username}>
                <Button
                  variant="ghost"
                  size="small"
                  aria-label={`Allow ${username} back`}
                  disabled={allow.busy}
                  onClick={() => allow.run(username)}
                >
                  Allow back
                </Button>
              </Entry>
            ))}
          </EntryList>
          <FormError>{allow.error}</FormError>
        </Setting>
      )}
    </>
  )
}

export function LeaveGroup({ group, owner }: { group: Group; owner: boolean }) {
  const navigate = useNavigate()
  const leave = useAction(() => api.leaveGroup(group.slug), {
    onSuccess: () => navigate({ to: '/groups' }),
    refresh: [keys.groups],
  })
  const alone = group.member_count === 1
  const about = !owner
    ? 'The others stop seeing your time.'
    : alone
      ? 'You are the only one here, so this deletes the group.'
      : 'The member who has been here longest becomes the owner.'
  return (
    <Setting title="Leave the group" about={about}>
      <Button
        variant="secondary"
        disabled={leave.busy}
        onClick={async () => {
          if (await ask({ title: `Leave ${group.name}?`, about: about, yes: 'Leave', danger: true })) leave.run()
        }}
      >
        Leave
      </Button>
      <FormError>{leave.error}</FormError>
    </Setting>
  )
}

export function DeleteGroup({ group }: { group: Group }) {
  const navigate = useNavigate()
  const remove = useAction(() => api.deleteGroup(group.slug), {
    onSuccess: () => navigate({ to: '/groups' }),
    refresh: [keys.groups],
  })
  return (
    <Setting title="Delete the group" about="For everyone in it. Nobody’s time is deleted.">
      <Button
        variant="danger"
        disabled={remove.busy}
        onClick={async () => {
          if (
            await ask({
              title: `Delete ${group.name} for everyone?`,
              about: 'You can’t undo this.',
              yes: 'Delete group',
              danger: true,
            })
          )
            remove.run()
        }}
      >
        Delete group
      </Button>
      <FormError>{remove.error}</FormError>
    </Setting>
  )
}
