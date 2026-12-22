import { useQuery } from '@tanstack/react-query'
import { Button } from '@/components/base/buttons/button'
import { InstallCommand } from '../../components/connect'
import { LinesSkeleton } from '../../components/loading'
import { Entry, EntryList } from '../../components/ui/entry-list'
import { FormError, LoadError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { at } from '../../lib/format'
import { computersQuery } from '../../lib/queries'

/** Each computer signed in through the browser has a key of its own, so one
 * lost laptop is revoked without touching the others. */
export function Computers() {
  const q = useQuery(computersQuery)
  const revoke = useAction(api.deleteComputer, { refresh: [computersQuery.queryKey] })
  return (
    <Setting
      title="Computers"
      about="Each computer you allow in the browser gets a key of its own. A computer’s key can send time and read it in your editor, nothing else. Revoke one you no longer use."
    >
      {q.isPending ? (
        <LinesSkeleton />
      ) : q.isError ? (
        <LoadError what="your computers" error={q.error} onRetry={q.refetch} />
      ) : q.data.length === 0 ? (
        <p>No computers yet.</p>
      ) : (
        <EntryList label="Signed-in computers">
          {q.data.map((c) => (
            <Entry
              key={c.id}
              title={c.name}
              detail={`key …${c.hint} · ${c.last_used ? `used ${at.ago(c.last_used)}` : 'not used yet'} · added ${at.ago(c.created)}`}
            >
              <Button
                variant="ghost"
                aria-label={`Revoke ${c.name}`}
                disabled={revoke.busy}
                onClick={() => revoke.run(c.id)}
              >
                Revoke
              </Button>
            </Entry>
          ))}
        </EntryList>
      )}
      <FormError>{revoke.error}</FormError>
      <details>
        <summary>Add a computer</summary>
        <InstallCommand />
        <p>
          Already have the program there? Run <code>timecodin login -server {window.location.origin}</code>.
        </p>
      </details>
    </Setting>
  )
}
