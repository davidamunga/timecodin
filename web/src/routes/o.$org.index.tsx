import { useMemo, useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { keepPreviousData, useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useHotkey } from '@tanstack/react-hotkeys'
import { RiArrowLeftSLine, RiArrowRightSLine } from '@remixicon/react'
import { Button } from '@/components/base/buttons/button'
import { DateRangePicker } from '@/components/base/date-picker/date-range-picker'
import { parseDate } from '@internationalized/date'
import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import { ActivityGrid } from '../components/ActivityGrid'
import { insightsQuery, Now } from '../components/Now'
import { CalmDays, RhythmClock, WeekTimeline } from '../components/Patterns'
import { Milestones } from '../components/Milestones'
import { ProjectStream } from '../components/Stream'
import { LineSplit } from '../components/LineSplit'
import { DailyChart } from '../components/DailyChart'
import { Ledger } from '../components/Ledger'
import { ProjectsTable } from '../components/ProjectsTable'
import { SectionHead } from '../components/Masthead'
import { projectColors, rankSegments } from '../lib/colors'
import { api, rangeEndingToday, type Item, type MemberTotal, type Summaries } from '../lib/api'
import { duration, hoursMinutes, label, merge, percentChange } from '../lib/format'
import { meQuery } from '../lib/session'
import { useOrg } from './o.$org'
import { ReportSkeleton, RowsSkeleton } from '../components/Loading'

export const Route = createFileRoute('/o/$org/')({ component: Overview })

const RANGES = ['7', '30', '90', 'custom'] as const
type Range = (typeof RANGES)[number]
type CompareMode = 'previous' | 'year'

const parseDay = (s: string) => {
  const [y, m, d] = s.split('-').map(Number)
  return new Date(y, m - 1, d)
}
const dayString = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
const addDays = (s: string, n: number) => {
  const d = parseDay(s)
  d.setDate(d.getDate() + n)
  return dayString(d)
}
const daysBetween = (a: string, b: string) => Math.round((parseDay(b).getTime() - parseDay(a).getTime()) / 86400000) + 1

/** The period to set against cur: the same length just before it, or the
 * same dates a year earlier. */
function comparison(cur: { start: string; end: string }, mode: CompareMode) {
  if (mode === 'year') {
    const shift = (s: string) => {
      const d = parseDay(s)
      d.setFullYear(d.getFullYear() - 1)
      return dayString(d)
    }
    return { start: shift(cur.start), end: shift(cur.end) }
  }
  const n = daysBetween(cur.start, cur.end)
  return { start: addDays(cur.start, -n), end: addDays(cur.start, -1) }
}

function Overview() {
  const org = useOrg()
  const { data: me } = useSuspenseQuery(meQuery)
  const [range, setRange] = useState<Range>('7')
  const [offset, setOffset] = useState(0) // periods back from today
  const [custom, setCustom] = useState(() => rangeEndingToday(14, 0))
  const [compareMode, setCompareMode] = useState<CompareMode>('previous')
  const [comparing, setComparing] = useState(false)
  const n = range === 'custom' ? daysBetween(custom.start, custom.end) : Number(range)

  const cur = range === 'custom' ? custom : rangeEndingToday(n, offset * n)
  const prev = comparison(cur, compareMode)
  const today = rangeEndingToday(1, 0).end
  const q = useQuery({
    queryKey: ['summaries', org.slug, cur.start, cur.end],
    queryFn: () => api.orgSummaries(org.slug, cur.start, cur.end),
    placeholderData: keepPreviousData,
  })
  const before = useQuery({
    queryKey: ['summaries', org.slug, prev.start, prev.end],
    queryFn: () => api.orgSummaries(org.slug, prev.start, prev.end),
  })
  // 90 days for the stream and trends; the same query the 90-day view uses.
  const quarter = rangeEndingToday(90, 0)
  const long = useQuery({
    queryKey: ['summaries', org.slug, quarter.start, quarter.end],
    queryFn: () => api.orgSummaries(org.slug, quarter.start, quarter.end),
  })

  useHotkey('1', () => pick('7'))
  useHotkey('2', () => pick('30'))
  useHotkey('3', () => pick('90'))
  useHotkey('[', () => setOffset((o) => o + 1), { enabled: range !== 'custom' })
  useHotkey(']', () => setOffset((o) => Math.max(0, o - 1)), { enabled: range !== 'custom' })
  useHotkey('C', () => setComparing((c) => !c))

  function pick(r: Range) {
    setRange(r)
    setOffset(0)
  }

  const s = q.data

  return (
    <div className="page overview">
      <Now team={!org.personal} />

      <div className="ov-controls">
        <p className="eyebrow">
          <span className="ov-period">{s ? label.range(s.start, s.end) : label.range(cur.start, cur.end)}</span>
          {' · '}
          <button type="button" className="linklike" aria-pressed={comparing} aria-keyshortcuts="C" onClick={() => setComparing(!comparing)}>
            {comparing ? 'Hide comparison' : 'Compare'}
          </button>
          {s && s.cumulative_total.seconds > 0 && (
            <>
              {' · '}
              <a className="linklike" href={api.reportUrl(org.slug, cur.start, cur.end)} download>
                CSV
              </a>
            </>
          )}
        </p>
        <div className="row-actions">
          <Button
            variant="secondary"
            size="small"
            iconOnly
            leadingIcon={RiArrowLeftSLine}
            onClick={() => setOffset((o) => o + 1)}
            aria-label="Earlier period"
            aria-keyshortcuts="["
            disabled={range === 'custom'}
          />
          <SegmentedControl aria-label="Period" value={range} onValueChange={(v) => v && pick(v as Range)} className="segmented">
            <SegmentedControlIndicator />
            {RANGES.map((r, i) => (
              <SegmentedControlItem key={r} value={r} aria-keyshortcuts={String(i + 1)}>
                {r === 'custom' ? (
                  'Custom'
                ) : (
                  <>
                    {r}
                    <span className="ov-unit-long"> days</span>
                    <span className="ov-unit-short">d</span>
                  </>
                )}
              </SegmentedControlItem>
            ))}
          </SegmentedControl>
          <Button
            variant="secondary"
            size="small"
            iconOnly
            leadingIcon={RiArrowRightSLine}
            onClick={() => setOffset((o) => Math.max(0, o - 1))}
            disabled={offset === 0 || range === 'custom'}
            aria-label="Later period"
            aria-keyshortcuts="]"
          />
        </div>
        {range === 'custom' && (
          <div className="range-pick">
            <DateRangePicker
              aria-label="Custom period"
              value={{ start: parseDate(custom.start), end: parseDate(custom.end) }}
              maxValue={parseDate(today)}
              maxDays={366}
              onChange={(v) => {
                if (!v) return
                // The end-date box accepts any typed date; hold it to today.
                const end = v.end.toString() > today ? today : v.end.toString()
                const start = v.start.toString() > end ? end : v.start.toString()
                if (daysBetween(start, end) <= 366) setCustom({ start, end })
              }}
            />
          </div>
        )}
      </div>

      {q.isError ? (
        <p role="alert" className="field-error" style={{ textAlign: 'center' }}>
          Couldn’t load this period. {(q.error as Error).message}
        </p>
      ) : !s ? (
        <ReportSkeleton />
      ) : s.cumulative_total.seconds === 0 && offset === 0 ? (
        <FirstRun personal={org.personal} slug={org.slug} />
      ) : (
        <>
          {comparing && <Compare s={s} prev={before.data} mode={compareMode} onMode={setCompareMode} />}
          <Report
            s={s}
            prev={before.data}
            prevLabel={compareMode === 'year' ? 'on the same dates last year' : 'on the period before'}
            long={long.data}
            personal={org.personal}
            me={me.username}
            slug={org.slug}
          />
        </>
      )}
    </div>
  )
}

const periodWord = (n: number) => (n === 7 ? 'week' : n === 30 ? 'month' : n === 90 ? 'quarter' : n === 1 ? 'day' : 'stretch')

/** One sentence that says what kind of period this was, before any numbers. */
function story(active: number, days: number) {
  const share = days ? active / days : 0
  const kind = share >= 0.85 ? 'A steady' : share >= 0.5 ? 'An on-and-off' : active > 0 ? 'A quiet' : 'An empty'
  return `${kind} ${periodWord(days)}`
}

type View = 'days' | 'flow' | 'week'

/** The side column keeps lists short: the top five, and the rest as Other. */
function top(items: Item[], n = 5): Item[] {
  if (items.length <= n + 1) return items
  const rest = items.slice(n)
  const other = rest.reduce((a, x) => ({ ...a, total_seconds: a.total_seconds + x.total_seconds, percent: a.percent + x.percent }), { name: `Other (${rest.length})`, total_seconds: 0, percent: 0 })
  return [...items.slice(0, n), other]
}

function Report({
  s,
  prev,
  prevLabel,
  long,
  personal,
  me,
  slug,
}: {
  s: Summaries
  prev?: Summaries
  prevLabel: string
  long?: Summaries
  personal: boolean
  me: string
  slug: string
}) {
  const [view, setView] = useState<View>('days')
  const insights = useQuery(insightsQuery).data
  const total = s.cumulative_total.seconds
  const { h, m } = hoursMinutes(total)
  const projects = useMemo(() => merge(s.data, (d) => d.projects), [s])
  const languages = useMemo(() => merge(s.data, (d) => d.languages), [s])
  const editors = useMemo(() => merge(s.data, (d) => d.editors), [s])
  const machines = useMemo(() => merge(s.data, (d) => d.machines), [s])
  const weekColors = useMemo(() => projectColors(rankSegments(insights?.week.flatMap((d) => d.segments) ?? [])), [insights])
  const delta = prev ? percentChange(total, prev.cumulative_total.seconds) : null
  const best = s.data.reduce((a, d) => (d.total_seconds > a.total_seconds ? d : a), s.data[0])
  const active = s.data.filter((d) => d.total_seconds > 0).length
  const self = personal || s.scope === 'self'
  const who = self ? 'You' : 'The team'
  const topLang = languages.find((l) => l.name !== 'Other' && l.name !== 'unknown')
  const topProject = projects.find((p) => p.name !== 'Other')
  const hasStream = !!long && long.data.some((d) => d.total_seconds > 0)
  const hasWeek = !!insights && insights.week.some((d) => d.seconds > 0)
  const views: { v: View; label: string }[] = [
    { v: 'days', label: 'By day' },
    ...(hasStream ? [{ v: 'flow' as View, label: '90-day flow' }] : []),
    ...(hasWeek ? [{ v: 'week' as View, label: 'Your week' }] : []),
  ]
  const shown = views.some((x) => x.v === view) ? view : 'days'
  const hasLines = !!s.lines && s.lines.ai + s.lines.human > 0

  return (
    <>
      <section className="ov-summary" aria-label="Summary">
        <div className="ov-story">
          <h1 className="ov-headline">
            {story(active, s.data.length)}: {active} of {s.data.length} days coded
            {delta !== null && (
              <>
                ,{' '}
                <span className={delta >= 0 ? 'delta-up' : 'delta-down'}>
                  {delta >= 0 ? 'up' : 'down'} {Math.abs(delta)}%
                </span>
              </>
            )}
          </h1>
          <p className="ov-sub">
            {who} coded across <b>{projects.length}</b> {projects.length === 1 ? 'project' : 'projects'}
            {topProject && (
              <>
                , most of it on <b>{topProject.name}</b>
              </>
            )}
            {topLang && (
              <>
                {' '}
                in <b>{topLang.name}</b>
              </>
            )}
            .{delta !== null && <> Compared with {prevLabel.replace(/^on /, '')}.</>}
          </p>
        </div>
        <p className="ov-total num" aria-label={`${duration(total)} in total`}>
          {h}
          <small>h</small>
          {String(m).padStart(2, '0')}
          <small>m</small>
        </p>
        <dl className="ov-facts">
          <div>
            <dt>Daily average</dt>
            <dd className="num">{duration(s.daily_average_secs)}</dd>
          </div>
          <div>
            <dt>Best day</dt>
            <dd className="num">
              {best && best.total_seconds > 0 ? duration(best.total_seconds) : '—'}
              {best && best.total_seconds > 0 && <small>{label.weekdayDay(best.date)}</small>}
            </dd>
          </div>
          <div>
            <dt>Projects</dt>
            <dd className="num">{projects.length}</dd>
          </div>
          <div>
            <dt>Top language</dt>
            <dd>{topLang?.name ?? '—'}</dd>
          </div>
        </dl>
      </section>

      <div className="ov-main">
        <div className="ov-col">
          <section className="ov-card" aria-label="Time">
            <div className="ov-card-head">
              <h2>Time</h2>
              {views.length > 1 && (
                <SegmentedControl aria-label="Chart" value={shown} onValueChange={(v) => v && setView(v as View)} className="segmented segmented-sm">
                  <SegmentedControlIndicator />
                  {views.map((x) => (
                    <SegmentedControlItem key={x.v} value={x.v}>
                      {x.label}
                    </SegmentedControlItem>
                  ))}
                </SegmentedControl>
              )}
            </div>
            {shown === 'days' && <DailyChart days={s.data} />}
            {shown === 'flow' && long && <ProjectStream s={long} bare />}
            {shown === 'week' && insights && <WeekTimeline week={insights.week} frozen={insights.streak.frozen} colors={weekColors} />}
          </section>

          <section className="ov-card" aria-label="Projects">
            <div className="ov-card-head">
              <h2>Projects</h2>
              <span className="muted small">{projects.length}</span>
            </div>
            <ProjectsTable s={s} slug={slug} lines={s.lines} />
          </section>
        </div>

        <aside className="ov-rail" aria-label="More about this period">
          {!personal && <Standings members={s.members} scope={s.scope} me={me} />}
          <section className="ov-card">
            <div className="ov-card-head">
              <h2>Languages</h2>
            </div>
            <Ledger items={top(languages)} noun="language" />
          </section>
          <section className="ov-card">
            <div className="ov-card-head">
              <h2>Editors</h2>
            </div>
            <Ledger items={top(editors)} noun="editor" />
            {machines.length > 1 && (
              <>
                <div className="ov-card-head ov-card-sub">
                  <h2>Machines</h2>
                </div>
                <Ledger items={top(machines)} noun="machine" />
              </>
            )}
          </section>
        </aside>
      </div>

      {(insights || hasLines) && (
        <section className="ov-findings" aria-label="Patterns">
          {insights && insights.rhythm.hours.some((x) => x > 0) && (
            <div className="ov-card">
              <RhythmClock rhythm={insights.rhythm} />
            </div>
          )}
          {insights && hasWeek && (
            <div className="ov-card">
              <CalmDays week={insights.week} calm={insights.calm} />
            </div>
          )}
          {hasLines && (
            <div className="ov-card ov-wide">
              <LineSplit lines={s.lines!} trend={long?.lines} bare />
            </div>
          )}
        </section>
      )}

      <div className="ov-long">
        <ActivityGrid slug={slug} />
        <Milestones />
      </div>
    </>
  )
}

function Standings({ members, scope, me }: { members: MemberTotal[]; scope: 'all' | 'self'; me: string }) {
  return (
    <section className="ov-card">
      <div className="ov-card-head">
        <h2>Leaderboard</h2>
        <span className="muted small">days coded, then focus</span>
      </div>
      {scope === 'self' && <p className="role-note">Member totals are for admins here, so this is you.</p>}
      <ol className="standings">
        {members.map((m, i) => (
          <li key={m.username}>
            <span className="place num">
              {i + 1}
              <Move m={m} />
            </span>
            <span className="person">
              <span>
                <span className="who-name">{m.username}</span>
                {m.username === me && <span className="muted"> (you{m.hidden ? ', hidden' : ''})</span>}
                <span className="row-sub" style={{ display: 'block' }}>
                  {duration(m.total_seconds)}
                  {m.top_language ? ` · ${m.top_language}` : ''}
                </span>
              </span>
            </span>
            <span className="standing-score">
              <span className="num">
                <b>{m.active_days}</b> {m.active_days === 1 ? 'day' : 'days'}
              </span>
              <span className="num muted small">{m.focus_sessions ?? 0} focus</span>
            </span>
          </li>
        ))}
      </ol>
    </section>
  )
}

/** Places gained or lost since the period before. */
function Move({ m }: { m: MemberTotal }) {
  if (m.new) return <span className="move move-new" title="New this period">new</span>
  if (!m.move) return null
  const up = m.move > 0
  return (
    <span className={up ? 'move move-up' : 'move move-down'} title={`${up ? 'Up' : 'Down'} ${Math.abs(m.move)} since the period before`}>
      {up ? '▲' : '▼'}
      {Math.abs(m.move)}
    </span>
  )
}

/** The empty state explains setup instead of showing zeros. */
function FirstRun({ personal, slug }: { personal: boolean; slug: string }) {
  const origin = typeof window === 'undefined' ? '' : window.location.origin
  const [copied, setCopied] = useState(false)
  const snippet = `timecodin login -server ${origin}`
  return (
    <section className="hero" aria-label="Get started">
      <p className="score num">
        0<small>h</small>00<small>m</small>
      </p>
      <p className="lede">
        {personal
          ? 'Nothing recorded yet. Connect your computer, install the TimeCodin extension in your editor and start coding.'
          : 'Nobody in this organization has recorded time in this period.'}
      </p>
      {personal ? (
        <div style={{ width: 'min(100%, 26rem)', display: 'grid', gap: '0.6rem', marginTop: '1rem', textAlign: 'left' }}>
          <span className="label">
            Run on your computer. It opens your browser to allow it
          </span>
          <pre className="plain-input" style={{ whiteSpace: 'pre-wrap', margin: 0 }}>
            {snippet}
          </pre>
          <div>
            <button
              type="button"
              className="btn btn-sm"
              onClick={async () => {
                await navigator.clipboard.writeText(snippet)
                setCopied(true)
              }}
            >
              {copied ? 'Copied' : 'Copy'}
            </button>
          </div>
        </div>
      ) : (
        <Link to="/o/$org/members" params={{ org: slug }} className="btn btn-primary" style={{ marginTop: '0.5rem' }}>
          Invite members
        </Link>
      )}
    </section>
  )
}

/** This period beside another: the totals, then each project's change. */
function Compare({ s, prev, mode, onMode }: { s: Summaries; prev?: Summaries; mode: CompareMode; onMode: (m: CompareMode) => void }) {
  const projects = useMemo(() => merge(s.data, (d) => d.projects), [s])
  const before = useMemo(() => (prev ? merge(prev.data, (d) => d.projects) : []), [prev])
  const rows = useMemo(() => {
    const names = new Map<string, { now: number; then: number }>()
    for (const p of projects) if (p.name !== 'Other') names.set(p.name, { now: p.total_seconds, then: 0 })
    for (const p of before) {
      if (p.name === 'Other') continue
      const r = names.get(p.name) ?? { now: 0, then: 0 }
      r.then = p.total_seconds
      names.set(p.name, r)
    }
    return [...names.entries()].sort((a, b) => Math.max(b[1].now, b[1].then) - Math.max(a[1].now, a[1].then)).slice(0, 8)
  }, [projects, before])
  const days = (x: Summaries) => x.data.filter((d) => d.total_seconds > 0).length
  const change = (now: number, then: number) => {
    if (then === 0) return now > 0 ? <span className="delta-up">new</span> : <span className="muted">—</span>
    const p = percentChange(now, then) ?? 0
    return <span className={p >= 0 ? 'delta-up' : 'delta-down'}>{`${p >= 0 ? '+' : '−'}${Math.abs(p)}%`}</span>
  }
  const named = (list: { name: string }[]) => list.filter((p) => p.name !== 'Other').length
  const totals: [string, number, number, (v: number) => string][] = prev
    ? [
        ['Total', s.cumulative_total.seconds, prev.cumulative_total.seconds, duration],
        ['Daily average', s.daily_average_secs, prev.daily_average_secs, duration],
        ['Days coded', days(s), days(prev), String],
        ['Projects', named(projects), named(before), String],
      ]
    : []

  return (
    <section className="section compare" aria-label="Comparison" style={{ marginTop: 0 }}>
      <SectionHead
        title="Compare"
        aside={
          <SegmentedControl aria-label="Compare with" value={mode} onValueChange={(v) => v && onMode(v as CompareMode)} className="segmented">
            <SegmentedControlIndicator />
            <SegmentedControlItem value="previous">Period before</SegmentedControlItem>
            <SegmentedControlItem value="year">A year ago</SegmentedControlItem>
          </SegmentedControl>
        }
      />
      {!prev ? (
        <RowsSkeleton rows={4} label="Loading the comparison" />
      ) : (
        <table className="compare-table">
          <thead>
            <tr>
              <th scope="col">
                <span className="sr-only">Measure</span>
              </th>
              <th scope="col">{label.range(s.start, s.end)}</th>
              <th scope="col">{label.range(prev.start, prev.end)}</th>
              <th scope="col">Change</th>
            </tr>
          </thead>
          <tbody>
            {totals.map(([name, now, then, fmt]) => (
              <tr key={name}>
                <th scope="row">{name}</th>
                <td className="num">{fmt(now)}</td>
                <td className="num muted">{fmt(then)}</td>
                <td className="num">{change(now, then)}</td>
              </tr>
            ))}
            {rows.length > 0 && (
              <tr className="compare-sep">
                <th scope="rowgroup" colSpan={4}>
                  Projects
                </th>
              </tr>
            )}
            {rows.map(([name, r]) => (
              <tr key={name}>
                <th scope="row">{name}</th>
                <td className="num">{r.now ? duration(r.now) : '—'}</td>
                <td className="num muted">{r.then ? duration(r.then) : '—'}</td>
                <td className="num">{change(r.now, r.then)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}
