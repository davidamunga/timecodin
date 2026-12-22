import { type QueryKey, useMutation, useQueryClient } from '@tanstack/react-query'
import { errorMessage } from '../lib/errors'

type Options<V, T> = {
  /** Runs once it worked, before anything is read again. */
  onSuccess?: (data: T, variables: V) => unknown
  /** What to read again afterwards. */
  refresh?: QueryKey[]
  /** Words for a failure, when the server's own won't do. */
  describe?: (err: unknown) => string | null
}

/** A change the person asked for: runs it, says while it is running, and keeps
 * the reason when it fails, ready to show beside the control. */
export function useAction<V = void, T = unknown>(
  fn: (variables: V) => Promise<T>,
  { onSuccess, refresh, describe = errorMessage }: Options<V, T> = {},
) {
  const qc = useQueryClient()
  const m = useMutation({
    mutationFn: fn,
    onSuccess: async (data, variables) => {
      await onSuccess?.(data, variables)
      await Promise.all((refresh ?? []).map((queryKey) => qc.invalidateQueries({ queryKey })))
    },
  })
  return {
    run: m.mutate,
    /** The same, for a form that waits to hear whether it worked. */
    attempt: (variables: V) =>
      m.mutateAsync(variables).then(
        () => true,
        () => false,
      ),
    busy: m.isPending,
    /** What is being sent, to show at once: it falls away if it fails. */
    pending: m.isPending ? m.variables : undefined,
    done: m.isSuccess,
    data: m.data,
    error: m.error ? describe(m.error) : null,
    reset: m.reset,
  }
}
