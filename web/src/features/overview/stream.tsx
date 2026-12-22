import { type ReactNode, useMemo, useState } from 'react'
import { SectionHead } from '../../components/masthead'
import type { Lines, Summaries } from '../../lib/api'
import { projectColors } from '../../lib/colors'
import { duration, label, merge } from '../../lib/format'

const SERIES = 5
const W = 640
const H = 200

type Week = { start: string; values: Map<string, number>; total: number }

/** Whole 7-day chunks counted back from the last day, oldest first, so the
 * newest week is never a short one. */
function chunks<T>(days: T[]): T[][] {
  const out: T[][] = []
  for (let end = days.length; end - 7 >= 0; end -= 7) out.unshift(days.slice(end - 7, end))
  return out
}

function weeks(days: Summaries['data'], names: string[]): Week[] {
  const out: Week[] = []
  for (const chunk of chunks(days)) {
    const values = new Map(names.map((n) => [n, 0]))
    let total = 0
    for (const d of chunk) {
      for (const p of d.projects) {
        const key = names.includes(p.name) ? p.name : 'Other'
        values.set(key, (values.get(key) ?? 0) + p.total_seconds)
        total += p.total_seconds
      }
    }
    out.push({ start: chunk[0].date, values, total })
  }
  return out
}

/** A smooth path through points (Catmull-Rom turned into Béziers). */
function smooth(pts: [number, number][]) {
  if (pts.length < 2) return ''
  let d = `M${pts[0][0]},${pts[0][1]}`
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[Math.max(0, i - 1)]
    const p1 = pts[i]
    const p2 = pts[i + 1]
    const p3 = pts[Math.min(pts.length - 1, i + 2)]
    const c1 = [p1[0] + (p2[0] - p0[0]) / 6, p1[1] + (p2[1] - p0[1]) / 6]
    const c2 = [p2[0] - (p3[0] - p1[0]) / 6, p2[1] - (p3[1] - p1[1]) / 6]
    d += ` C${c1[0]},${c1[1]} ${c2[0]},${c2[1]} ${p2[0]},${p2[1]}`
  }
  return d
}

/**
 * Where time went week by week over 90 days, as a stream: each project is a
 * band whose thickness is its hours, centered so shifts in focus read as
 * the stream bending from one project to another.
 */
/** bare drops the section and heading, for use inside a card that has its own. */
export function ProjectStream({ s, bare }: { s: Summaries; bare?: boolean }) {
  const [hover, setHover] = useState<string | null>(null)
  const model = useMemo(() => {
    const ranked = merge(s.data, (d) => d.projects).filter((p) => p.name !== 'Other')
    const named = ranked.slice(0, SERIES).map((p) => p.name)
    const series =
      ranked.length > SERIES || merge(s.data, (d) => d.projects).some((p) => p.name === 'Other')
        ? [...named, 'Other']
        : named
    const ws = weeks(s.data, named)
    const peak = Math.max(1, ...ws.map((w) => w.total))
    const x = (i: number) => (ws.length === 1 ? W / 2 : (i / (ws.length - 1)) * W)
    const y = (secs: number) => (secs / peak) * (H - 16)
    // Silhouette layout: each week's stack is centered on the middle line.
    const bands = series.map((name) => ({
      name,
      top: [] as [number, number][],
      bottom: [] as [number, number][],
      total: 0,
      widest: { i: 0, h: 0 },
    }))
    ws.forEach((w, i) => {
      let base = H / 2 - y(w.total) / 2
      series.forEach((name, k) => {
        const v = w.values.get(name) ?? 0
        const h = y(v)
        bands[k].bottom.push([x(i), base])
        bands[k].top.push([x(i), base + h])
        bands[k].total += v
        if (h > bands[k].widest.h) bands[k].widest = { i, h }
        base += h
      })
    })
    const colors = projectColors(named)
    return { ws, bands, colors, x }
  }, [s])

  if (model.ws.length < 2 || model.bands.length === 0) return null
  const { ws, bands, colors, x } = model

  return (
    <Wrap bare={bare} weeks={ws.length}>
      <svg
        viewBox={`0 0 ${W} ${H}`}
        className="stream"
        role="img"
        aria-label="Weekly time by project over 90 days"
        onMouseLeave={() => setHover(null)}
      >
        {bands.map((b) => {
          const back = [...b.top].reverse()
          const d = `${smooth(b.bottom)} L${back[0][0]},${back[0][1]} ${smooth(back)
            .slice(1)
            .replace(/^[^C]*/, '')} Z`
          return (
            // biome-ignore lint/a11y/noStaticElementInteractions: pointing only dims the other bands; the legend says the same in words
            <path
              key={b.name}
              d={d}
              fill={colors(b.name)}
              className={hover && hover !== b.name ? 'stream-band dim' : 'stream-band'}
              onMouseEnter={() => setHover(b.name)}
            >
              <title>
                {b.name}: {duration(b.total)}
              </title>
            </path>
          )
        })}
        {bands.map((b) => {
          if (b.widest.h < 16) return null
          const i = Math.min(Math.max(b.widest.i, 1), ws.length - 2)
          const mid = (b.bottom[i][1] + b.top[i][1]) / 2
          return (
            <text
              key={b.name}
              x={x(i)}
              y={mid + 4}
              textAnchor="middle"
              className={b === bands[0] ? 'stream-label on-accent' : 'stream-label'}
            >
              {b.name}
            </text>
          )
        })}
      </svg>
      <div className="stream-axis small muted" aria-hidden>
        <span>{label.monthDay(ws[0].start)}</span>
        <span>{label.monthDay(ws[Math.floor(ws.length / 2)].start)}</span>
        <span>Last 7 days</span>
      </div>
      <p className="legend small">
        {bands.map((b) => (
          // biome-ignore lint/a11y/noStaticElementInteractions: as above
          <span key={b.name} onMouseEnter={() => setHover(b.name)} onMouseLeave={() => setHover(null)}>
            <i className="dot" style={{ background: colors(b.name) }} />
            {b.name} <span className="muted">{duration(b.total)}</span>
          </span>
        ))}
      </p>
    </Wrap>
  )
}

function Wrap({ bare, weeks, children }: { bare?: boolean; weeks: number; children: ReactNode }) {
  if (bare) return <div>{children}</div>
  return (
    <section className="section" aria-label="Project stream">
      <SectionHead
        title="Where the time flowed"
        aside={<span className="muted small">weekly, last {weeks} weeks</span>}
      />
      {children}
    </section>
  )
}

/**
 * The share of changed lines written with AI, week by week. The line is the
 * share; faint columns behind it show how many lines changed, so a spike on a
 * quiet week reads as one.
 */
export function AiTrend({ lines }: { lines: Lines }) {
  const ws: { start: string; ai: number; human: number }[] = []
  for (const chunk of chunks(lines.days)) {
    ws.push({
      start: chunk[0].date,
      ai: chunk.reduce((a, d) => a + d.ai, 0),
      human: chunk.reduce((a, d) => a + d.human, 0),
    })
  }
  const used = ws.filter((w) => w.ai + w.human > 0)
  if (used.length < 2) return null
  const h = 120
  const x = (i: number) => 8 + (i / (ws.length - 1)) * (W - 16)
  const yShare = (v: number) => 10 + (1 - v) * (h - 20)
  const most = Math.max(...ws.map((w) => w.ai + w.human))
  const pts: [number, number][] = []
  ws.forEach((w, i) => {
    const t = w.ai + w.human
    if (t > 0) pts.push([x(i), yShare(w.ai / t)])
  })
  const last = used[used.length - 1]
  const first = used[0]
  const nowShare = Math.round((last.ai / (last.ai + last.human)) * 100)
  const thenShare = Math.round((first.ai / (first.ai + first.human)) * 100)
  return (
    <div className="ai-trend">
      <p className="small">
        <b className="num">{nowShare}%</b> written with AI this week
        <span className="muted">
          {' '}
          · {thenShare}% {ws.length} weeks ago
        </span>
      </p>
      <svg viewBox={`0 0 ${W} ${h}`} role="img" aria-label={`AI share of changed lines by week, now ${nowShare}%`}>
        {ws.map((w, i) => {
          const t = w.ai + w.human
          if (!t) return null
          const bh = (t / most) * (h - 20)
          return <rect key={w.start} x={x(i) - 6} y={h - 10 - bh} width={12} height={bh} className="ai-vol" rx={2} />
        })}
        <line x1={0} x2={W} y1={yShare(0.5)} y2={yShare(0.5)} className="ai-mid" />
        <text x={W} y={yShare(0.5) + (last.ai >= last.human ? 14 : -6)} textAnchor="end" className="clock-label">
          50%
        </text>
        <path d={smooth(pts)} className="ai-line" />
        {pts.map(([px, py], i) => (
          <circle key={px} cx={px} cy={py} r={i === pts.length - 1 ? 4 : 2.5} className="ai-dot" />
        ))}
      </svg>
    </div>
  )
}
