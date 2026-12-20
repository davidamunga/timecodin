import { useMemo, useState } from 'react'
import type { FileNode } from '../lib/api'
import { duration } from '../lib/format'

type Rect = { x: number; y: number; w: number; h: number }
type Cell = Rect & { node: FileNode }

/**
 * Squarified treemap layout (Bruls, Huizing, van Wijk): lay children out in
 * rows along the shorter side, starting a new row when adding the next child
 * would make the row's worst aspect ratio worse.
 */
function squarify(nodes: FileNode[], box: Rect): Cell[] {
  const total = nodes.reduce((a, n) => a + n.seconds, 0)
  if (!total || box.w <= 0 || box.h <= 0) return []
  const scale = (box.w * box.h) / total
  const items = nodes.filter((n) => n.seconds > 0).map((n) => ({ node: n, area: n.seconds * scale }))
  const out: Cell[] = []
  let { x, y, w, h } = box
  let row: typeof items = []
  const worst = (r: typeof items, side: number) => {
    const s = r.reduce((a, i) => a + i.area, 0)
    const max = Math.max(...r.map((i) => i.area))
    const min = Math.min(...r.map((i) => i.area))
    return Math.max((side * side * max) / (s * s), (s * s) / (side * side * min))
  }
  const place = (r: typeof items) => {
    const s = r.reduce((a, i) => a + i.area, 0)
    if (w >= h) {
      const cw = s / h
      let cy = y
      for (const i of r) {
        const ch = i.area / cw
        out.push({ x, y: cy, w: cw, h: ch, node: i.node })
        cy += ch
      }
      x += cw
      w -= cw
    } else {
      const ch = s / w
      let cx = x
      for (const i of r) {
        const cw = i.area / ch
        out.push({ x: cx, y, w: cw, h: ch, node: i.node })
        cx += cw
      }
      y += ch
      h -= ch
    }
  }
  for (const item of items) {
    const side = Math.min(w, h)
    if (row.length === 0 || worst([...row, item], side) <= worst(row, side)) {
      row.push(item)
    } else {
      place(row)
      row = [item]
    }
  }
  if (row.length) place(row)
  return out
}

const W = 640
const H = 320
const SHADES = ['var(--ts-chart-1)', 'var(--ts-chart-2)', 'var(--ts-chart-3)', 'var(--ts-chart-4)', 'var(--ts-chart-5)', 'var(--ts-chart-6)']

/**
 * Where in the code the time went. Each top-level directory is a block, its
 * files and folders inside it; click a directory to zoom in.
 */
export function Treemap({ root }: { root: FileNode }) {
  const [trail, setTrail] = useState<FileNode[]>([])
  const at = trail.length ? trail[trail.length - 1] : root
  const groups = useMemo(() => squarify(at.children ?? [], { x: 0, y: 0, w: W, h: H }), [at])
  if (!root.children?.length) return null

  return (
    <div className="treemap">
      <nav className="treemap-trail small" aria-label="Folder">
        <button type="button" className="linklike" onClick={() => setTrail([])} disabled={!trail.length}>
          All files
        </button>
        {trail.map((n, i) => (
          <span key={n.path}>
            {' / '}
            <button type="button" className="linklike" onClick={() => setTrail(trail.slice(0, i + 1))} disabled={i === trail.length - 1}>
              {n.name}
            </button>
          </span>
        ))}
        <span className="muted"> · {duration(at.seconds)}</span>
      </nav>
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Time by folder and file">
        {groups.map((g, gi) => {
          const color = SHADES[gi % SHADES.length]
          const pad = 3
          const inner = g.node.children?.length ? squarify(g.node.children, { x: g.x + pad, y: g.y + 18, w: g.w - pad * 2, h: g.h - 18 - pad }) : []
          const canZoom = !!g.node.children?.length
          return (
            <g
              key={g.node.path}
              className={canZoom ? 'tm-group zoomable' : 'tm-group'}
              onClick={() => canZoom && setTrail([...trail, g.node])}
            >
              <rect x={g.x + 1} y={g.y + 1} width={Math.max(0, g.w - 2)} height={Math.max(0, g.h - 2)} rx={4} className="tm-frame" style={{ fill: color }} />
              {inner.length === 0 && <rect x={g.x + 1} y={g.y + 1} width={Math.max(0, g.w - 2)} height={Math.max(0, g.h - 2)} rx={4} className="tm-solid" style={{ fill: color }} />}
              {inner.map((c) => (
                <rect key={c.node.path} x={c.x + 0.75} y={c.y + 0.75} width={Math.max(0, c.w - 1.5)} height={Math.max(0, c.h - 1.5)} rx={2} className="tm-cell" style={{ fill: color }}>
                  <title>
                    {c.node.name}
                    {c.node.rest ? ` (${c.node.rest} small items)` : ''}: {duration(c.node.seconds)}
                  </title>
                </rect>
              ))}
              {g.w > 54 && g.h > 22 && (
                <text x={g.x + 7} y={g.y + 13} className="tm-label">
                  {fit(g.node.name, g.w - 14)}
                  {g.w > 130 && <tspan className="tm-time"> {duration(g.node.seconds)}</tspan>}
                </text>
              )}
              {inner.map((c) =>
                c.w > 60 && c.h > 26 ? (
                  <text key={c.node.path} x={c.x + 6} y={c.y + 15} className="tm-sub">
                    {fit(c.node.name, c.w - 12)}
                  </text>
                ) : null,
              )}
              <title>
                {g.node.name}: {duration(g.node.seconds)}
                {canZoom ? ' (click to open)' : ''}
              </title>
            </g>
          )
        })}
      </svg>
    </div>
  )
}

/** Trim a label to roughly fit a width in pixels at ~6px a character. */
function fit(s: string, px: number) {
  const n = Math.floor(px / 6.2)
  return s.length <= n ? s : s.slice(0, Math.max(1, n - 1)) + '…'
}
