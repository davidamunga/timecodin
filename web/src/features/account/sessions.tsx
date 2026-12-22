import { useQuery } from '@tanstack/react-query'
import { Button } from '@/components/base/buttons/button'
import { LinesSkeleton } from '../../components/loading'
import { Entry, EntryList } from '../../components/ui/entry-list'
import { FormError, LoadError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api, type SessionInfo } from '../../lib/api'
import { at } from '../../lib/format'
import { deviceName } from '../../lib/passkey'
import { sessionsQuery } from '../../lib/queries'

const detail = (s: SessionInfo) =>
  [
    s.current ? 'this browser' : s.last_seen && `active ${at.ago(s.last_seen)}`,
    s.ip && `from ${s.ip}`,
    s.created && `signed in ${at.ago(s.created)}`,
  ]
    .filter(Boolean)
    .join(' · ')

export function Sessions() {
  const q = useQuery(sessionsQuery)
  const end = useAction(api.endSession, { refresh: [sessionsQuery.queryKey] })
  const endOthers = useAction(api.revokeSessions, { refresh: [sessionsQuery.queryKey] })
  const busy = end.busy || endOthers.busy
  const others = (q.data ?? []).filter((s) => !s.current).length
  return (
    <Setting
      title="Signed-in browsers"
      about="Every browser signed in to your account. Sign out one you don’t recognize, then change your password. Computers in your editor have their own list above."
    >
      {q.isPending ? (
        <LinesSkeleton />
      ) : q.isError ? (
        <LoadError what="your browsers" error={q.error} onRetry={q.refetch} />
      ) : (
        <EntryList label="Signed-in browsers">
          {q.data.map((s) => (
            <Entry key={s.id} title={deviceName(s.agent ?? '')} detail={detail(s)}>
              {!s.current && (
                <Button variant="ghost" size="small" disabled={busy} onClick={() => end.run(s.id)}>
                  Sign out
                </Button>
              )}
            </Entry>
          ))}
        </EntryList>
      )}
      {others > 1 && (
        <Button variant="secondary" className="self-start" disabled={busy} onClick={() => endOthers.run()}>
          Sign out all other browsers
        </Button>
      )}
      <FormError>{end.error ?? endOthers.error}</FormError>
    </Setting>
  )
}
