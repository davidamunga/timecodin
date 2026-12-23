import type { ReactNode } from 'react'
import { Button } from '@/components/base/buttons/button'
import type { ServerEvent } from '../../lib/api'
import { at } from '../../lib/format'
import { RowsSkeleton } from '../loading'
import { LoadError } from './feedback'

type Pages = {
  isPending: boolean
  data?: { pages: { data: ServerEvent[] }[] }
  error: unknown
  refetch: () => unknown
  hasNextPage: boolean
  isFetchingNextPage: boolean
  isFetchNextPageError: boolean
  fetchNextPage: () => unknown
}

/** What happened, newest first, a page at a time. */
export function EventLog({
  query: q,
  say,
  empty,
}: {
  query: Pages
  say: (e: ServerEvent) => ReactNode
  empty: string
}) {
  if (q.isPending) return <RowsSkeleton rows={8} label="Loading activity" />
  if (!q.data) return <LoadError what="the activity" error={q.error} onRetry={q.refetch} />
  const events = q.data.pages.flatMap((p) => p.data)
  if (events.length === 0) return <p className="muted small">{empty}</p>
  return (
    <div>
      <ol className="audit-log event-log">
        {events.map((e) => (
          <li key={e.id}>
            <time dateTime={new Date(e.created_at * 1000).toISOString()} title={at.dateTime(e.created_at)}>
              {at.dayTime(e.created_at)}
            </time>
            <span>{say(e)}</span>
            {e.ip && <span className="muted">{e.ip}</span>}
          </li>
        ))}
      </ol>
      {q.isFetchNextPageError && <LoadError what="older activity" error={q.error} onRetry={q.fetchNextPage} />}
      {q.hasNextPage && !q.isFetchNextPageError && (
        <Button variant="secondary" disabled={q.isFetchingNextPage} onClick={() => q.fetchNextPage()}>
          {q.isFetchingNextPage ? 'Loading…' : 'Older'}
        </Button>
      )}
    </div>
  )
}
