import { useQuery } from '@tanstack/react-query'
import { Chip } from '@/components/base/badges/chip'
import { Button } from '@/components/base/buttons/button'
import { RowsSkeleton } from '../../components/loading'
import { Masthead, SectionHead } from '../../components/masthead'
import { CopyButton } from '../../components/ui/copy-button'
import { FormError, LoadError } from '../../components/ui/feedback'
import { Segmented } from '../../components/ui/segmented'
import { useAction } from '../../hooks/use-action'
import { useTitle } from '../../hooks/use-title'
import { ApiError, api, type BoardDays, type Group } from '../../lib/api'
import { ask } from '../../lib/ask'
import { plural } from '../../lib/format'
import { groupQuery, keys } from '../../lib/queries'
import { GetCounted } from '../community/get-counted'
import { Ranking } from '../community/ranking'
import { GroupInvite } from './group-invite'
import { DeleteGroup, GroupSettings, LeaveGroup } from './group-settings'

type Props = { slug: string; days: BoardDays; onDays: (days: BoardDays) => void }

/** A group inside the app. */
export function GroupPage({ slug, days, onDays }: Props) {
  const q = useQuery(groupQuery(slug, days))
  const remove = useAction((username: string) => api.removeFromGroup(slug, username), { refresh: [keys.groups] })
  const crumbs = [{ label: 'Groups', to: '/groups' }, { label: q.data?.group.name ?? 'Group' }]

  useTitle(q.data?.group.name)

  if (q.isPending) return <RowsSkeleton rows={5} label="Loading group" />
  // Left, removed or deleted: what was loaded before is no longer theirs to see.
  const gone = q.error instanceof ApiError && q.error.status === 404
  if (!q.data || gone)
    return (
      <div className="page">
        {gone ? (
          <Masthead crumbs={crumbs} title="No such group">
            It may have been deleted, or it is private and you’re not in it.
          </Masthead>
        ) : (
          <>
            <Masthead crumbs={crumbs} title="Group" />
            <LoadError what="this group" error={q.error} onRetry={q.refetch} />
          </>
        )}
      </div>
    )

  const { group, role, data, removed, can_delete, pending } = q.data
  const member = role === 'owner' || role === 'member'
  const owner = role === 'owner'
  return (
    <div className="page" key={group.slug}>
      <Masthead
        crumbs={crumbs}
        title={
          <>
            <bdi>{group.name}</bdi>{' '}
            <Chip variant="caption" color="neutral" className="align-middle">
              {group.private ? 'Private' : 'Public'}
            </Chip>
          </>
        }
        actions={
          !group.private && <CopyButton label="Copy link" text={`${window.location.origin}/groups/${group.slug}`} />
        }
      >
        {group.description && <bdi>{group.description}</bdi>}
      </Masthead>
      {member ? (
        <GetCounted place={group.name} />
      ) : role === 'removed' ? (
        <p className="role-note">The owner removed you from this group, so you can’t join it.</p>
      ) : (
        <JoinGroup group={group} />
      )}

      <div className="page-controls">
        <Segmented
          label="Period"
          value={String(days) as '7' | '30'}
          onChange={(v) => onDays(v === '30' ? 30 : 7)}
          options={[
            { value: '7', label: '7 days' },
            { value: '30', label: '30 days' },
          ]}
        />
      </div>
      <FormError center>{remove.error}</FormError>
      <Ranking
        rows={data}
        label={`Members of ${group.name}`}
        actions={(r) =>
          owner &&
          !r.you && (
            <Button
              variant="ghost"
              size="small"
              aria-label={`Remove ${r.username}`}
              disabled={remove.busy}
              onClick={async () => {
                if (
                  await ask({
                    title: `Remove ${r.username} from ${group.name}?`,
                    about: group.private ? 'The invite link stops working too.' : undefined,
                    yes: 'Remove',
                    danger: true,
                  })
                )
                  remove.run(r.username)
              }}
            >
              Remove
            </Button>
          )
        }
      />
      <p className="muted small text-center" role="status">
        {pending
          ? 'Still adding up some people’s time…'
          : `${plural(group.member_count, 'member')}. Time typed in by hand doesn’t count.`}
      </p>

      {(member || can_delete) && (
        <section className="section">
          <SectionHead title="Group" />
          {(owner || (member && !group.private)) && <GroupInvite group={group} />}
          {owner && <GroupSettings group={group} removed={removed ?? []} />}
          {member && <LeaveGroup group={group} owner={owner} />}
          {can_delete && <DeleteGroup group={group} />}
        </section>
      )}
    </div>
  )
}

function JoinGroup({ group }: { group: Group }) {
  const join = useAction(() => api.joinGroup(group.slug), { refresh: [keys.groups] })
  return (
    <section className="join-board" aria-label="Join this group">
      <p>
        Join to see where you stand. It shows your name, picture, country, coding time and top languages to everyone
        signed in here, since this group is public.
      </p>
      <Button disabled={join.busy} onClick={() => join.run()}>
        Join group
      </Button>
      <FormError>{join.error}</FormError>
    </section>
  )
}
