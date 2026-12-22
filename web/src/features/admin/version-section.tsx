import { SectionHead } from '../../components/masthead'
import { CopyButton } from '../../components/ui/copy-button'
import type { AdminView } from '../../lib/api'

/** The points of some release notes, as plain text: "**Bold** [link](url)"
 * reads "Bold link". Anything else in them is on the release's page. */
function points(notes: string): string[] {
  const out: string[] = []
  for (const line of notes.split(/\r?\n/)) {
    if (/^[-*] /.test(line)) out.push(line.slice(2))
    else if (out.length && /^ +\S/.test(line)) out[out.length - 1] += ` ${line.trim()}`
  }
  return out.map((p) => p.replace(/\[([^\]]*)\]\([^)]*\)/g, '$1').replace(/\*\*|`/g, ''))
}

/** On the Server page: which version this is, and how to get a newer one. */
export function VersionSection({ view: v }: { view: AdminView }) {
  const u = v.update
  const dev = v.version === 'dev'
  const news = u ? points(u.notes) : []
  return (
    <section className="section">
      <SectionHead
        title="Version"
        aside={<span className="muted small">{dev ? 'Your own build' : `This is v${v.version}`}</span>}
      />
      {u ? (
        <div className="setting">
          <div>
            <h3>{u.tag} is out</h3>
            {news.length > 0 && (
              <ul className="release-points">
                {news.map((p) => (
                  <li key={p}>{p}</li>
                ))}
              </ul>
            )}
            {u.page && (
              <p>
                <a href={u.page} target="_blank" rel="noreferrer">
                  Release notes
                </a>
              </p>
            )}
          </div>
          <div className="setting-control">
            <p>Run this on the server:</p>
            <code className="token-value">{v.update_command}</code>
            <span>
              <CopyButton text={v.update_command} />
            </span>
          </div>
        </div>
      ) : (
        <p className="muted small">
          {v.update_check
            ? 'No newer version found. This server asks GitHub about once a day.'
            : dev
              ? 'Only released versions look for newer ones.'
              : 'This server doesn’t look for new versions: -update-check is off.'}
        </p>
      )}
    </section>
  )
}
