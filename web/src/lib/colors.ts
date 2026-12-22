/**
 * One color per project, shared by every chart on a page so a project keeps
 * its color from the timeline to the stream. Ranked projects take the chart
 * palette in order; the rest, and "Other", share the quiet last tone.
 */
export const PALETTE = [
  'var(--ts-chart-1)',
  'var(--ts-chart-2)',
  'var(--ts-chart-3)',
  'var(--ts-chart-4)',
  'var(--ts-chart-5)',
]
export const REST = 'var(--ts-chart-6)'

export type Colors = (project: string) => string

export function projectColors(ranked: string[]): Colors {
  const map = new Map<string, string>()
  for (const name of ranked.filter((n) => n !== 'Other')) {
    if (map.size >= PALETTE.length) break
    map.set(name, PALETTE[map.size])
  }
  return (p) => map.get(p) ?? REST
}

/** Projects ranked by time across the given segments. */
export function rankSegments(segs: { start: number; end: number; project: string }[]) {
  const t = new Map<string, number>()
  for (const s of segs) t.set(s.project, (t.get(s.project) ?? 0) + (s.end - s.start))
  return [...t.entries()].sort((a, b) => b[1] - a[1]).map(([p]) => p)
}
