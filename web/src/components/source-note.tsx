import { Link } from '@tanstack/react-router'
import { useSource } from '../hooks/use-source'
import { useVersion } from '../hooks/use-version'
import { GitHubMark } from './github'

/** The foot of every page: TimeCodin is AGPL software, and this is where
 * this server's source is. The server says where, with -source-url. */
export function SourceNote() {
  const source = useSource()
  const version = useVersion()
  return (
    <footer className="site-foot">
      <p>
        <Link to="/about">About</Link>
        <Link to="/help">Help</Link>
        <Link to="/changelog">What’s new</Link>
        {source === undefined && (
          <span className="await" aria-hidden>
            <GitHubMark />
            GitHub
          </span>
        )}
        {source && (
          <a href={source.url} rel="noreferrer" target="_blank">
            {source.github && <GitHubMark />}
            {source.github ? 'GitHub' : 'Source code'}
          </a>
        )}
        <a href="/licenses.txt" target="_blank" rel="noopener">
          Licenses
        </a>
      </p>
      <p>
        {!version && (
          <span className="await" aria-hidden>
            TimeCodin 0.0.0 ·{' '}
          </span>
        )}
        {version && (
          <>
            <Link to="/changelog">TimeCodin {version}</Link> ·{' '}
          </>
        )}
        Free software under the{' '}
        <a href="https://www.gnu.org/licenses/agpl-3.0.html" rel="noreferrer" target="_blank">
          AGPL
        </a>
      </p>
    </footer>
  )
}
