import { useQuery } from '@tanstack/react-query'
import { api } from '../lib/api'

/** The foot of every page: TimeCodin is AGPL software, and this is where
 * this server's source is. The server says where, with -source-url. */
export function SourceNote() {
  const { data } = useQuery({ queryKey: ['config'], queryFn: api.config, staleTime: Infinity })
  if (!data?.source) return null
  return (
    <footer className="site-foot">
      TimeCodin is free software under the{' '}
      <a href="https://www.gnu.org/licenses/agpl-3.0.html" rel="noreferrer" target="_blank">
        AGPL
      </a>
      .{' '}
      <a href={data.source} rel="noreferrer" target="_blank">
        Source code
      </a>
      {' · '}
      <a href="/licenses.txt" target="_blank" rel="noopener">
        Licenses
      </a>
    </footer>
  )
}
