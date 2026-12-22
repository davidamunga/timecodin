import type { FileNode } from '../../lib/api'

export type Rect = { x: number; y: number; w: number; h: number }
export type Cell = Rect & { node: FileNode }

/**
 * Squarified treemap layout (Bruls, Huizing, van Wijk): lay children out in
 * rows along the shorter side, starting a new row when adding the next child
 * would make the row's worst aspect ratio worse.
 */
export function squarify(nodes: FileNode[], box: Rect): Cell[] {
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
