import { useQuery, useQueryClient } from '@tanstack/react-query'
import { FormError, LoadError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { SwitchField } from '../../components/ui/switch-field'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { keys, membershipQuery } from '../../lib/queries'

/** Each member's own choice, whatever their role. */
export function Visibility({ slug }: { slug: string }) {
  const qc = useQueryClient()
  const query = membershipQuery(slug)
  const q = useQuery(query)
  const save = useAction((on: boolean) => api.setMembership(slug, on), {
    onSuccess: (m) => qc.setQueryData(query.queryKey, m),
    refresh: [keys.summaries(slug)],
  })
  const on = save.pending ?? q.data?.on_leaderboard ?? true
  return (
    <Setting
      title="Show me on the leaderboard"
      about="When off, other people don’t see your name or time in the standings. Your time still counts toward the organization’s total."
    >
      {q.isError ? (
        <LoadError what="your choice" error={q.error} onRetry={q.refetch} />
      ) : (
        <SwitchField label="Show me on the leaderboard" checked={on} disabled={q.isPending} onChange={save.run}>
          {on ? 'Shown' : 'Hidden'}
        </SwitchField>
      )}
      <FormError>{save.error}</FormError>
    </Setting>
  )
}
