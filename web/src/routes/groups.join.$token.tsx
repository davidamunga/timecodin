import { useQuery } from '@tanstack/react-query'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { Button } from '@/components/base/buttons/button'
import { AuthPage } from '../components/ui/auth-page'
import { FormError, LoadError } from '../components/ui/feedback'
import { GroupWelcome } from '../features/groups/group-welcome'
import { useAction } from '../hooks/use-action'
import { ApiError, api } from '../lib/api'
import { groupInviteQuery, keys, meQuery } from '../lib/queries'

/** Where a private group's link leads. */
export const Route = createFileRoute('/groups/join/$token')({ component: JoinGroup })

function JoinGroup() {
  const { token } = Route.useParams()
  const invite = useQuery(groupInviteQuery(token))
  const me = useQuery({ ...meQuery, retry: false })

  if (invite.isPending || me.isPending)
    return (
      <AuthPage>
        <p className="muted" role="status">
          Checking the invite…
        </p>
      </AuthPage>
    )
  if (invite.isError)
    return invite.error instanceof ApiError && invite.error.status === 404 ? (
      <AuthPage
        title="This link no longer works"
        intro={<p>The group’s owner may have made a new one. Ask them for it.</p>}
      />
    ) : (
      <AuthPage title="Your invite">
        <LoadError what="the invite" error={invite.error} onRetry={invite.refetch} />
      </AuthPage>
    )

  return (
    <GroupWelcome group={invite.data} next={`/groups/join/${token}`}>
      {me.data && <Accept token={token} username={me.data.username} />}
    </GroupWelcome>
  )
}

function Accept({ token, username }: { token: string; username: string }) {
  const navigate = useNavigate()
  const join = useAction(() => api.acceptGroupInvite(token), {
    onSuccess: (g) => navigate({ to: '/groups/$group', params: { group: g.slug } }),
    refresh: [keys.groups],
  })
  return (
    <div className="invite-actions">
      <Button disabled={join.busy} onClick={() => join.run()}>
        {join.busy ? 'Joining…' : `Join as ${username}`}
      </Button>
      <FormError>{join.error}</FormError>
    </div>
  )
}
