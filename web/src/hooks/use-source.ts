import { useQuery } from '@tanstack/react-query'
import { configQuery } from '../lib/queries'

/** This server's source, which a changed copy may keep somewhere other than
 * GitHub: then it is only words in the footer, and nothing in the header. */
export function useSource() {
  const { data } = useQuery({ ...configQuery, staleTime: Number.POSITIVE_INFINITY })
  const url = data?.source
  return url ? { url, github: url.startsWith('https://github.com/') } : null
}
