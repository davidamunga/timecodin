import { useQueryClient } from '@tanstack/react-query'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { keys, meQuery, profileQuery } from '../../lib/queries'

/** Everywhere a name or picture shows. */
export const profileViews = [meQuery.queryKey, keys.leaderboard, keys.groups, keys.public]

export function useSaveProfile() {
  const qc = useQueryClient()
  return useAction(api.setProfile, {
    onSuccess: (p) => qc.setQueryData(profileQuery.queryKey, p),
    refresh: profileViews,
  })
}
