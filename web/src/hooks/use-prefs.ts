import { useQueryClient } from '@tanstack/react-query'
import { api } from '../lib/api'
import { insightsQuery, prefsQuery } from '../lib/queries'
import { useAction } from './use-action'

/** Saves a preference change and refreshes everything that reads it. */
export function useSavePrefs(onSaved?: () => void) {
  const qc = useQueryClient()
  return useAction(api.setPrefs, {
    onSuccess: (prefs) => {
      qc.setQueryData(prefsQuery.queryKey, prefs)
      onSaved?.()
    },
    refresh: [insightsQuery.queryKey],
  })
}
