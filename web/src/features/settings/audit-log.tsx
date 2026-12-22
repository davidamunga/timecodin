import { useInfiniteQuery } from '@tanstack/react-query'
import { Button } from '@/components/base/buttons/button'
import { LinesSkeleton } from '../../components/loading'
import { LoadError } from '../../components/ui/feedback'
import type { AuditEntry } from '../../lib/api'
import { at } from '../../lib/format'
import { auditQuery } from '../../lib/queries'

const VERBS: Record<string, string> = {
  'member.add': 'added',
  'member.ask': 'invited',
  'member.unask': 'took back the invitation to',
  'member.join': 'joined',
  'member.leave': 'left',
  'member.remove': 'removed',
  'member.role': 'changed the role of',
  'org.rename': 'renamed the organization',
  'org.settings': 'changed settings',
  'invite.create': 'made an invite link',
  'invite.revoke': 'revoked an invite link',
  'team.create': 'made the team',
  'team.delete': 'deleted the team',
}
const WITH_ROLE = ['member.add', 'member.ask', 'member.join']
const NO_DETAIL = ['member.remove', 'member.leave']

const detail = (e: AuditEntry) =>
  WITH_ROLE.includes(e.action) ? `as ${e.detail}` : NO_DETAIL.includes(e.action) ? '' : e.detail

/** Who changed what: roles, removals, invites and settings. */
export function AuditLog({ org }: { org: string }) {
  const q = useInfiniteQuery(auditQuery(org))
  if (q.isPending) return <LinesSkeleton label="Loading activity" />
  if (!q.data) return <LoadError what="the activity" error={q.error} onRetry={q.refetch} />
  const entries = q.data.pages.flatMap((p) => p.data)
  if (entries.length === 0)
    return <p className="muted small">Role changes, removals, invites and settings changes will show up here.</p>
  return (
    <>
      <ol className="audit-log">
        {entries.map((e) => (
          <AuditLine key={e.id} entry={e} />
        ))}
      </ol>
      {q.isFetchNextPageError && <LoadError what="older activity" error={q.error} onRetry={q.fetchNextPage} />}
      {q.hasNextPage && !q.isFetchNextPageError && (
        <Button variant="secondary" disabled={q.isFetchingNextPage} onClick={() => q.fetchNextPage()}>
          {q.isFetchingNextPage ? 'Loading…' : 'Older'}
        </Button>
      )}
    </>
  )
}

function AuditLine({ entry: e }: { entry: AuditEntry }) {
  const when = new Date(e.created_at * 1000)
  const more = detail(e)
  return (
    <li>
      <time dateTime={when.toISOString()} title={when.toLocaleString()}>
        {at.monthDay(e.created_at)}
      </time>
      <span>
        <b>{e.actor}</b> {VERBS[e.action] ?? e.action}
        {e.target && (
          <>
            {' '}
            <b>{e.target}</b>
          </>
        )}
        {more && <span className="muted">{` · ${more}`}</span>}
      </span>
    </li>
  )
}
