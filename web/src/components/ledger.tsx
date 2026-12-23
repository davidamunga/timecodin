// Only the rows in view exist and each is placed by hand, which a real <table> cannot do, so the roles say it.
// biome-ignore-all lint/a11y/useSemanticElements: see above
// biome-ignore-all lint/a11y/useFocusableInteractive: nothing in the table is operated, only read

import { useVirtualizer } from '@tanstack/react-virtual'
import { type ReactNode, useRef } from 'react'
import type { Item } from '../lib/api'
import { duration } from '../lib/format'
import { editorName, type LogoKind } from '../lib/logos'
import { TechLogo } from './tech-logo'

const ROW = 46
const TONES = ['var(--ts-chart-1)', 'var(--ts-chart-2)', 'var(--ts-chart-3)', 'var(--ts-chart-4)', 'var(--ts-chart-5)']

/** Time per name: the name and time on one line, a thin bar beneath. Long
 * lists (a busy quarter can touch hundreds of projects) are virtualized.
 * With `matchChart`, the top five bars use the chart's series colours. */
export function Ledger({
  items,
  noun,
  matchChart = false,
  renderName,
  logo,
}: {
  items: Item[]
  noun: string
  matchChart?: boolean
  /** Wraps a name, for example in a link to its own page. */
  renderName?: (name: string) => ReactNode
  /** Puts a logo before each name. A machine gets its system's. */
  logo?: LogoKind
}) {
  const scroller = useRef<HTMLDivElement>(null)
  const v = useVirtualizer({
    count: items.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => ROW,
    overscan: 8,
  })
  const max = items[0]?.total_seconds ?? 1

  if (items.length === 0) return <p className="empty-note">No {noun}s in this period.</p>

  return (
    <div role="table" aria-label={`Time by ${noun}`} aria-rowcount={items.length + 1}>
      <div role="row" className="sr-only">
        <span role="columnheader">{noun}</span>
        <span role="columnheader">Time and share</span>
      </div>
      <div ref={scroller} className="ledger-scroll">
        <div style={{ height: v.getTotalSize(), position: 'relative' }}>
          {v.getVirtualItems().map((row) => {
            const it = items[row.index]
            const tone = matchChart ? (row.index < 5 ? TONES[row.index] : 'var(--ts-chart-6)') : 'var(--accent)'
            return (
              <div
                key={it.name}
                role="row"
                aria-rowindex={row.index + 2}
                className="ledger-row"
                style={{
                  position: 'absolute',
                  top: 0,
                  left: 0,
                  right: 0,
                  height: ROW,
                  transform: `translateY(${row.start}px)`,
                }}
              >
                <span role="cell" className={logo ? 'ledger-name with-logo' : 'ledger-name'} title={it.name}>
                  {logo && <TechLogo kind={logo} name={logo === 'system' ? (it.system ?? '') : it.name} />}
                  {renderName ? renderName(it.name) : logo === 'editor' ? editorName(it.name) : it.name}
                </span>
                <span role="cell" className="ledger-time num">
                  {duration(it.total_seconds)}
                  <small>{Math.round(it.percent)}%</small>
                </span>
                <span className="bar" aria-hidden>
                  <i
                    style={{
                      width: `${(it.total_seconds / max) * 100}%`,
                      ['--tone' as string]: tone,
                      animationDelay: `${Math.min(row.index, 10) * 35}ms`,
                    }}
                  />
                </span>
              </div>
            )
          })}
        </div>
      </div>
    </div>
  )
}
