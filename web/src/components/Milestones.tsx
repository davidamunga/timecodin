import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import type { Progress } from '../lib/api'
import { duration, label } from '../lib/format'
import { SectionHead } from './Masthead'
import { insightsQuery } from './Now'

const value = (p: Progress, v: number) => (p.unit === 'seconds' ? duration(v) : p.unit === 'days' ? `${v} ${v === 1 ? 'day' : 'days'}` : String(v))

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
            {next.map((p) => {
              const pct = Math.min(100, (p.value / p.target) * 100)
              return (
                <li key={p.key}>
                  <div className="ms-row">
                    <span>{p.label}</span>
                    <span className="num small muted">
                      {value(p, p.value)} / {value(p, p.target)}
                    </span>
                  </div>
                  <div className="ms-bar" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(pct)} aria-label={p.label}>
                    <i style={{ width: `${pct}%` }} />
                  </div>
                </li>
              )
            })}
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
                  <span className="ms-mark" aria-hidden />
                  <span>{m.label}</span>
                  <span className="num small muted">{label.long(m.date)}</span>
                </li>
              ))}
            </ol>
          )}
          {earned.length > 6 && (
            <button type="button" className="linklike small muted" onClick={() => setAll(!all)}>
              {all ? 'Show fewer' : `Show all ${earned.length}`}
            </button>
          )}
        </div>
      </div>
    </section>
  )
}
