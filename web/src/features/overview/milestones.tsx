import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { LinkButton } from '@/components/base/buttons/link-button'
import { SectionHead } from '../../components/masthead'
import { ProgressBar } from '../../components/ui/progress-bar'
import type { Progress } from '../../lib/api'
import { duration, label, plural } from '../../lib/format'
import { insightsQuery } from '../../lib/queries'

const value = (p: Progress, v: number) =>
  p.unit === 'seconds' ? duration(v) : p.unit === 'days' ? plural(v, 'day') : String(v)

/** What you're close to next, and what you've already reached. */
export function Milestones() {
  const q = useQuery(insightsQuery)
  const [all, setAll] = useState(false)
  if (!q.data) return null
  const { next, earned } = q.data.milestones
  if (!next.length && !earned.length) return null
  const shown = all ? earned : earned.slice(0, 6)
  return (
    <section className="section" aria-label="Milestones">
      <SectionHead title="Milestones" aside={<span className="muted small">{earned.length} reached</span>} />
      <div className="milestones">
        <div>
          <h3 className="ms-head">Next up</h3>
          <ul className="ms-next">
            {next.map((p) => (
              <li key={p.key}>
                <div className="ms-row">
                  <span>{p.label}</span>
                  <span className="num small muted">
                    {value(p, p.value)} / {value(p, p.target)}
                  </span>
                </div>
                <ProgressBar label={p.label} value={p.value} max={p.target} />
              </li>
            ))}
          </ul>
        </div>
        <div>
          <h3 className="ms-head">Reached</h3>
          {earned.length === 0 ? (
            <p className="muted small">Your first one is close.</p>
          ) : (
            <ol className="ms-earned">
              {shown.map((m) => (
                <li key={m.key}>
                  <span>{m.label}</span>
                  <span className="num small muted">{label.long(m.date)}</span>
                </li>
              ))}
            </ol>
          )}
          {earned.length > 6 && (
            <LinkButton variant="secondary" size="small" aria-expanded={all} onClick={() => setAll(!all)}>
              {all ? 'Show fewer' : `Show all ${earned.length}`}
            </LinkButton>
          )}
        </div>
      </div>
    </section>
  )
}
