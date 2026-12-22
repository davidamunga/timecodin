import { type CSSProperties, type KeyboardEvent, useMemo, useRef, useState } from 'react'
import { LinkButton } from '@/components/base/buttons/link-button'
import type { FileNode } from '../../lib/api'
import { duration } from '../../lib/format'
import { type Cell, squarify } from './squarify'

const W = 640
const H = 320
const SHADES = [
  'var(--ts-chart-1)',
  'var(--ts-chart-2)',
  'var(--ts-chart-3)',
  'var(--ts-chart-4)',
  'var(--ts-chart-5)',
  'var(--ts-chart-6)',
]

/**
 * Where in the code the time went. Each top-level directory is a block, its
 * files and folders inside it; click a directory to zoom in.
 */
export function Treemap({ root }: { root: FileNode }) {
  const [trail, setTrail] = useState<FileNode[]>([])
  const at = trail.length ? trail[trail.length - 1] : root
  const groups = useMemo(() => squarify(at.children ?? [], { x: 0, y: 0, w: W, h: H }), [at])
  // What was clicked is gone after a move, so focus goes to where you are now.
  const nav = useRef<HTMLElement>(null)
  const open = (next: FileNode[]) => {
    setTrail(next)
    nav.current?.focus()
  }
  if (!root.children?.length) return null

  return (
    <div className="treemap">
      <nav className="treemap-trail small" aria-label="Folder" ref={nav} tabIndex={-1}>
        <LinkButton variant="secondary" size="small" onClick={() => open([])} disabled={!trail.length}>
          All files
        </LinkButton>
        {trail.map((n, i) => (
          <span key={n.path}>
            {' / '}
            <LinkButton
              variant="secondary"
              size="small"
              onClick={() => open(trail.slice(0, i + 1))}
              disabled={i === trail.length - 1}
            >
              {n.name}
            </LinkButton>
          </span>
        ))}
        <span className="muted"> · {duration(at.seconds)}</span>
      </nav>
      {/* biome-ignore lint/a11y/useSemanticElements: a fieldset cannot hold a drawing */}
      <svg viewBox={`0 0 ${W} ${H}`} role="group" aria-label="Time by folder and file">
        {groups.map((g, i) => (
          <Block key={g.node.path} cell={g} color={SHADES[i % SHADES.length]} onOpen={() => open([...trail, g.node])} />
        ))}
      </svg>
    </div>
  )
}

const PAD = 3
const HEAD = 18

/** One directory or file, with what is inside it. Directories open. */
function Block({ cell: g, color, onOpen }: { cell: Cell; color: string; onOpen: () => void }) {
  const { children } = g.node
  const inner = children?.length
    ? squarify(children, { x: g.x + PAD, y: g.y + HEAD, w: g.w - PAD * 2, h: g.h - HEAD - PAD })
    : []
  const box = { x: g.x + 1, y: g.y + 1, width: Math.max(0, g.w - 2), height: Math.max(0, g.h - 2), rx: 4 }
  const summary = `${g.node.name}: ${duration(g.node.seconds)}`
  const opens = children?.length
    ? {
        role: 'button',
        tabIndex: 0,
        'aria-label': `Open ${summary}`,
        onClick: onOpen,
        onKeyDown: (e: KeyboardEvent) => {
          if (e.key !== 'Enter' && e.key !== ' ') return
          e.preventDefault()
          onOpen()
        },
      }
    : { role: 'img', 'aria-label': summary }

  return (
    <g
      className={children?.length ? 'tm-group zoomable' : 'tm-group'}
      style={{ '--tm': color } as CSSProperties}
      {...opens}
    >
      <title>{children?.length ? `${summary} (click to open)` : summary}</title>
      <rect {...box} className="tm-frame" />
      {inner.length === 0 && <rect {...box} className="tm-solid" />}
      {inner.map((c) => (
        <rect
          key={c.node.path}
          x={c.x + 0.75}
          y={c.y + 0.75}
          width={Math.max(0, c.w - 1.5)}
          height={Math.max(0, c.h - 1.5)}
          rx={2}
          className="tm-cell"
        >
          <title>{`${c.node.name}${c.node.rest ? ` (${c.node.rest} small items)` : ''}: ${duration(c.node.seconds)}`}</title>
        </rect>
      ))}
      {g.w > 54 && g.h > 22 && (
        <text x={g.x + 7} y={g.y + 13} className="tm-label">
          {fit(g.node.name, g.w - 14)}
          {g.w > 130 && <tspan className="tm-time"> {duration(g.node.seconds)}</tspan>}
        </text>
      )}
      {inner
        .filter((c) => c.w > 60 && c.h > 26)
        .map((c) => (
          <text key={c.node.path} x={c.x + 6} y={c.y + 15} className="tm-sub">
            {fit(c.node.name, c.w - 12)}
          </text>
        ))}
    </g>
  )
}

/** Trim a label to roughly fit a width in pixels at ~6px a character. */
function fit(s: string, px: number) {
  const n = Math.floor(px / 6.2)
  return s.length <= n ? s : `${s.slice(0, Math.max(1, n - 1))}…`
}
