import { useQuery } from '@tanstack/react-query'
import { configQuery } from '../lib/queries'

/** The version this server runs, like 0.7.0, or "dev" for one built by hand. */
export function useVersion() {
  const { data } = useQuery({ ...configQuery, staleTime: Number.POSITIVE_INFINITY })
  return data?.version
}
