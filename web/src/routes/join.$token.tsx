import { useQuery } from '@tanstack/react-query'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { Button } from '@/components/base/buttons/button'
import { RouterButton } from '@/components/ui/router-button'
import { AuthPage } from '../components/ui/auth-page'
import { FormError, LoadError } from '../components/ui/feedback'
import { useAction } from '../hooks/use-action'
import { useTitle } from '../hooks/use-title'
import { ApiError, api } from '../lib/api'
import { inviteQuery, meQuery, orgsQuery } from '../lib/queries'
import { queryClient } from '../lib/query'

export const Route = createFileRoute('/join/$token')({ component: Join })

function Join() {
  const { token } = Route.useParams()
  const invite = useQuery(inviteQuery(token))
  const me = useQuery({ ...meQuery, retry: false })
  useTitle(invite.data?.usable ? `You’re invited to join ${invite.data.org?.name ?? 'an organization'}` : undefined)

  if (invite.isPending || me.isPending)
    return (
      <AuthPage>
        <p className="muted" role="status">
          Checking the invite…
        </p>
      </AuthPage>
    )
  if (invite.isError)
    return invite.error instanceof ApiError ? (
      <AuthPage title="Invite not found" intro={<p>This link is not valid. Ask for a new one.</p>} />
    ) : (
      <AuthPage title="Your invite">
        <LoadError what="the invite" error={invite.error} onRetry={invite.refetch} />
      </AuthPage>
    )

  const inv = invite.data
  const name = inv.org?.name ?? 'an organization'
  if (!inv.usable) {
    const reason = inv.reason || 'it cannot be used'
    return (
      <AuthPage
        title="Invite no longer works"
        intro={
          <p>
            {reason.charAt(0).toUpperCase() + reason.slice(1)}. Ask {inv.invited_by || 'an admin'} of {name} for a new
            one.
          </p>
        }
      />
    )
  }
  return (
    <AuthPage
      title={`Join ${name}`}
      intro={
        <p>
          {inv.invited_by ? `${inv.invited_by} invited you` : 'You are invited'} as{' '}
          {inv.role === 'admin' ? 'an admin' : 'a member'}. Your time stays yours; the organization sees totals on its
          leaderboard.
        </p>
      }
    >
      {me.data ? (
        <Accept token={token} username={me.data.username} />
      ) : (
        <>
          <RouterButton to="/login" search={{ next: `/join/${token}` }}>
            Sign in to join
          </RouterButton>
          <p className="auth-foot muted small">
            New here? Choose <b>Sign up</b> on the next page; you’ll come straight back to this invite.
          </p>
        </>
      )}
    </AuthPage>
  )
}

function Accept({ token, username }: { token: string; username: string }) {
  const navigate = useNavigate()
  const join = useAction(() => api.acceptInvite(token), {
    onSuccess: async (r) => {
      await queryClient.invalidateQueries({ queryKey: orgsQuery.queryKey })
      await navigate({ to: '/o/$org', params: { org: r.org.slug } })
    },
  })
  return (
    <>
      <Button disabled={join.busy} onClick={() => join.run()}>
        {join.busy ? 'Joining…' : `Join as ${username}`}
      </Button>
      <FormError>{join.error}</FormError>
    </>
  )
}
