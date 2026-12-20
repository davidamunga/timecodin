import type { Lines } from '../lib/api'
import { SectionHead } from './Masthead'
import { AiTrend } from './Stream'

const num = new Intl.NumberFormat()
const pct = (part: number, whole: number) => (whole ? Math.round((part / whole) * 100) : 0)

/**
 * Who wrote the lines: an assistant or the person. Only editors whose plugin
 * reports line changes add to this, so it says so rather than implying a whole.
 */
export function LineSplit({ lines, trend, bare }: { lines: Lines; trend?: Lines; bare?: boolean }) {
  const total = lines.ai + lines.human
  const ai = pct(lines.ai, total)
  const top = lines.projects.slice(0, 6)
  return (
    <section className={bare ? undefined : 'section'} aria-label="Lines changed">
      {bare ? (
        <div className="ov-card-head">
          <h2>Lines changed</h2>
          <span className="muted small num">{num.format(total)}</span>
        </div>
      ) : (
        <SectionHead title="Lines changed" aside={<span className="muted small num">{num.format(total)}</span>} />
      )}
      <p className="lines-lede">
        <b className="num">{ai}%</b> written with AI, <b className="num">{100 - ai}%</b> by hand.
      </p>
      <div className="split-bar" role="img" aria-label={`${num.format(lines.ai)} lines with AI, ${num.format(lines.human)} by hand`}>
        <i className="split-ai" style={{ width: `${ai}%` }} />
        <i className="split-human" style={{ width: `${100 - ai}%` }} />
      </div>
      <p className="split-key small muted">
        <span>
          <i className="dot split-ai" /> AI {num.format(lines.ai)}
        </span>
        <span>
          <i className="dot split-human" /> Hand {num.format(lines.human)}
        </span>
      </p>

      {trend && <AiTrend lines={trend} />}

      {top.length > 1 && (
        <ul className="split-rows" aria-label="Lines changed by project">
          {top.map((p) => {
            const t = p.ai + p.human
            const share = pct(p.ai, t)
            return (
              <li key={p.name}>
                <span className="split-name">{p.name}</span>
                <span className="split-track" aria-hidden>
                  <i className="split-ai" style={{ width: `${share}%` }} />
                  <i className="split-human" style={{ width: `${100 - share}%` }} />
                </span>
                <span className="num small muted">{share}% AI</span>
              </li>
            )
          })}
        </ul>
      )}
      <p className="role-note">Counted from editors that report line changes; others add time but no lines.</p>
    </section>
  )
}
