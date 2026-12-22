import { useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'
import { NowSkeleton } from '../../components/loading'
import { SectionHead } from '../../components/masthead'
import { LoadError } from '../../components/ui/feedback'
import { ProgressBar } from '../../components/ui/progress-bar'
import type { InsightRecord, Insights } from '../../lib/api'
import { type Colors, projectColors, rankSegments } from '../../lib/colors'
import { duration, plural } from '../../lib/format'
import { insightsQuery } from '../../lib/queries'
import { DayBar } from './day-bar'
import { GoalRing } from './goal-ring'

/**
 * How you are doing right now: today as a timeline, then the week's goal, the streak and focus, side by side. These are always
 * the viewer's own numbers, whichever organization is open.
 */
export function Now({ team }: { team: boolean }) {
  const q = useQuery(insightsQuery)
  const colors = useMemo(() => projectColors(rankSegments(q.data?.week.flatMap((d) => d.segments) ?? [])), [q.data])
  if (q.isPending) return <NowSkeleton />
  if (!q.data) return <LoadError what="today" error={q.error} onRetry={q.refetch} />
  const n = q.data
  const fresh = n.records.filter((r) => r.new)

  return (
    <section className="section now" aria-label="You, right now">
      <TodayLine today={n.today} colors={colors} who={team ? 'You today' : 'Today'} />
      <div className="gauges">
        <GoalRing goal={n.goal} />
        <StreakGauge streak={n.streak} />
        <FocusGauge focus={n.focus} />
      </div>
      {n.project_goals.length > 0 && (
        <ul className="now-projects" aria-label="Project goals this week">
          {n.project_goals.map((g) => (
            <li key={g.project}>
              <div className="ms-row">
                <span>{g.project}</span>
                <span className="num small muted">
                  {duration(g.done)} / {duration(g.target)}
                </span>
              </div>
              <ProgressBar
                label={`${g.project} weekly goal`}
                value={g.done}
                max={g.target}
                reached={g.reached}
                color={colors(g.project)}
              />
            </li>
          ))}
        </ul>
      )}
      {fresh.length > 0 && (
        <p className="record-news" role="status">
          <span className="record-badge">New record</span>
          {fresh.map((r, i) => (
            <span key={r.key}>
              {i > 0 && ' · '}
              {r.label} <b className="num">{recordValue(r)}</b>
            </span>
          ))}
        </p>
      )}
    </section>
  )
}

function TodayLine({ today, colors, who }: { today: Insights['today']; colors: Colors; who: string }) {
  const projects = rankSegments(today.segments)
  return (
    <div className="today-line-wrap">
      <SectionHead
        title={who}
        aside={
          <span className="muted small num">
            {today.segments.length === 0
              ? 'Nothing yet'
              : `${duration(today.seconds)} · ${plural(projects.length, 'project')} · ${plural(today.switches, 'switch', 'switches')}`}
          </span>
        }
      />
      <DayBar date={today.date} segments={today.segments} colors={colors} now={Date.now() / 1000} ticks />
      {projects.length > 0 && (
        <p className="legend small">
          {projects.slice(0, 5).map((p) => (
            <span key={p}>
              <i className="dot" style={{ background: colors(p) }} />
              {p}
            </span>
          ))}
        </p>
      )}
    </div>
  )
}

function StreakGauge({ streak }: { streak: Insights['streak'] }) {
  const note =
    streak.current === 0
      ? `Code ${Math.round(streak.threshold / 60)} minutes to start one`
      : streak.today_done
        ? 'Today counts'
        : `Code ${Math.round(streak.threshold / 60)} minutes today to keep it`
  return (
    <div className="gauge">
      <p className="gauge-big num">
        <span className="sr-only">{streak.current}-day streak</span>
        <span className="contents" aria-hidden>
          {streak.current}
          <small>{streak.current === 1 ? 'day' : 'days'}</small>
        </span>
      </p>
      <div className="gauge-label">
        <span className="gauge-title">Streak</span>
        <span className="gauge-sub">{note}</span>
        <span
          className="freezes"
          title="A freeze covers one missed day. You earn one for each week of streak, up to two."
        >
          {[0, 1].map((i) => (
            <i key={i} className={i < streak.freezes ? 'freeze on' : 'freeze'} />
          ))}
          <span className="small muted">
            {streak.freezes === 0
              ? `freeze in ${plural(streak.next_freeze_in, 'day')}`
              : `${plural(streak.freezes, 'freeze')} ready`}
          </span>
        </span>
      </div>
    </div>
  )
}

function FocusGauge({ focus }: { focus: Insights['focus'] }) {
  const diff = focus.week - focus.last_week
  return (
    <div className="gauge">
      <p className="gauge-big num">
        <span className="sr-only">{plural(focus.today, 'focus session')} today</span>
        <span className="contents" aria-hidden>
          {focus.today}
          <small>today</small>
        </span>
      </p>
      <div className="gauge-label">
        <span className="gauge-title" title={`An unbroken run of ${focus.min_seconds / 60}+ minutes on one project`}>
          Focus sessions
        </span>
        <span className="gauge-sub">
          {focus.week} this week
          {diff !== 0 && (
            <span className={diff > 0 ? 'delta-up' : 'delta-down'}>
              {' '}
              {diff > 0 ? '+' : '−'}
              {Math.abs(diff)}
            </span>
          )}
        </span>
        {focus.longest > 0 && <span className="small muted">Longest {duration(focus.longest)}</span>}
      </div>
    </div>
  )
}

function recordValue(r: InsightRecord) {
  if (r.unit === 'seconds') return duration(r.value)
  if (r.unit === 'days') return plural(r.value, 'day')
  return String(r.value)
}
