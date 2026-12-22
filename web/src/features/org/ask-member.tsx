import { useForm } from '@tanstack/react-form'
import { useQuery } from '@tanstack/react-query'
import { Button } from '@/components/base/buttons/button'
import { Entry, EntryList } from '../../components/ui/entry-list'
import { FormError, LoadError } from '../../components/ui/feedback'
import { SelectField, TextField } from '../../components/ui/fields'
import { useAction } from '../../hooks/use-action'
import { ApiError, api, type Role } from '../../lib/api'
import { errorMessage } from '../../lib/errors'
import { membersQuery, orgRequestsQuery } from '../../lib/queries'

const roles = (isOwner: boolean): { value: Role; label: string }[] => [
  { value: 'member', label: 'Member' },
  ...(isOwner
    ? [
        { value: 'admin' as const, label: 'Admin' },
        { value: 'owner' as const, label: 'Owner' },
      ]
    : []),
]

/** Invite someone by username. They join when they say yes. */
export function AskMember({ slug, isOwner }: { slug: string; isOwner: boolean }) {
  const ask = useAction(
    (v: { username: string; role: Role }) => api.askMember(slug, v.username.trim().toLowerCase(), v.role),
    {
      refresh: [orgRequestsQuery(slug).queryKey],
      describe: (err) =>
        err instanceof ApiError && err.status === 404 ? 'No TimeCodin user by that name.' : errorMessage(err),
    },
  )
  const form = useForm({
    defaultValues: { username: '', role: 'member' as Role },
    onSubmit: async ({ value, formApi }) => {
      if (await ask.attempt(value)) formApi.reset()
    },
  })
  return (
    <section className="ask-member">
      <form
        className="inline-form"
        onSubmit={(e) => {
          e.preventDefault()
          form.handleSubmit()
        }}
      >
        <form.Field
          name="username"
          validators={{ onSubmit: ({ value }) => (!value.trim() ? 'Who should join?' : undefined) }}
        >
          {(field) => (
            <TextField
              label="Invite by username"
              placeholder="ada"
              autoComplete="off"
              spellCheck={false}
              value={field.state.value}
              onChange={field.handleChange}
              error={field.state.meta.errors[0]}
            />
          )}
        </form.Field>
        <form.Field name="role">
          {(field) => (
            <SelectField
              label="Role"
              value={field.state.value}
              onChange={field.handleChange}
              options={roles(isOwner)}
            />
          )}
        </form.Field>
        <Button type="submit" disabled={ask.busy}>
          Invite
        </Button>
        <FormError>{ask.error}</FormError>
      </form>
      <p className="role-note">They see the invitation next time they open TimeCodin, and join when they accept.</p>
      <Waiting slug={slug} />
    </section>
  )
}

function Waiting({ slug }: { slug: string }) {
  const q = useQuery(orgRequestsQuery(slug))
  const withdraw = useAction((username: string) => api.withdrawRequest(slug, username), {
    refresh: [orgRequestsQuery(slug).queryKey, membersQuery(slug).queryKey],
  })
  if (q.isError) return <LoadError what="open invitations" error={q.error} onRetry={q.refetch} />
  if (!q.data?.length) return null
  return (
    <>
      <EntryList label="Waiting for an answer">
        {q.data.map((r) => (
          <Entry
            key={r.username}
            title={r.username}
            detail={`${r.role} · invited by ${r.invited_by || 'someone'} · waiting for an answer`}
          >
            <Button
              variant="ghost"
              aria-label={`Take back the invitation to ${r.username}`}
              disabled={withdraw.busy}
              onClick={() => withdraw.run(r.username)}
            >
              Take back
            </Button>
          </Entry>
        ))}
      </EntryList>
      <FormError>{withdraw.error}</FormError>
    </>
  )
}
