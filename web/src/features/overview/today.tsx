import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { type ReactNode, useMemo } from 'react'
import { TodaySkeleton } from '../../components/loading'
import { LoadError } from '../../components/ui/feedback'
import type { InsightRecord, Insights, OrgListItem } from '../../lib/api'
import { projectColors, rankSegments } from '../../lib/colors'
import { duration, plural } from '../../lib/format'
import { insightsQuery } from '../../lib/queries'
import { DayBar } from './day-bar'

/**
 * Today at a glance: a timeline and one line of figures. It sits above the
 * period picker, which doesn't change it, and is always the viewer's own,
 * whichever organization is open.
 */
export function Today({ org }: { org: OrgListItem }) {
  const q = useQuery(insightsQuery)
  const colors = useMemo(() => projectColors(rankSegments(q.data?.week.flatMap((d) => d.segments) ?? [])), [q.data])
  if (q.isPending) return <TodaySkeleton />
  if (!q.data) return <LoadError what="today" error={q.error} onRetry={q.refetch} />
  const { today, goal, streak, focus, records } = q.data

  const projects = rankSegments(today.segments)
  const fresh = records.filter((r) => r.new)
  return (
    <section className="today" aria-label="Your day">
      <DayBar
        date={today.date}
        segments={today.segments}
        colors={colors}
        now={Date.now() / 1000}
        ticks
        label={today.seconds > 0 ? `Today: ${duration(today.seconds)} on ${projects.join(', ')}` : 'Nothing yet today'}
      />
      <ul className="today-facts">
        <TimeToday seconds={today.seconds} team={!org.personal} />
        {projects.length > 1 && (
          <li className="today-projects today-more">
            {projects.slice(0, 3).map((p) => (
              <span key={p}>
                <i className="dot" style={{ background: colors(p) }} />
                {p}
              </span>
            ))}
            {projects.length > 3 && <span>+{projects.length - 3}</span>}
          </li>
        )}
        <WeekGoal goal={goal} org={org.slug} />
        <Streak streak={streak} />
        {focus.today > 0 && (
          <Fact className="today-more" value={focus.today}>
            focus {focus.today === 1 ? 'session' : 'sessions'}
          </Fact>
        )}
      </ul>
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

function Fact({ value, className, children }: { value: ReactNode; className?: string; children: ReactNode }) {
  return (
    <li className={className}>
      <b className="num">{value}</b> {children}
    </li>
  )
}

/** Beside a team's numbers, says whose day this is. */
function TimeToday({ seconds, team }: { seconds: number; team: boolean }) {
  if (seconds === 0) return <li>Nothing yet today</li>
  if (!team) return <Fact value={duration(seconds)}>today</Fact>
  return (
    <li>
      You today <b className="num">{duration(seconds)}</b>
    </li>
  )
}

function WeekGoal({ goal, org }: { goal: Insights['goal']; org: string }) {
  if (goal.target === 0) {
    return (
      <li>
        <Link to="/o/$org/progress" params={{ org }}>
          Set a weekly goal
        </Link>
      </li>
    )
  }
  return (
    <Fact value={duration(goal.done)}>
      of {duration(goal.target).replace(' 0m', '')} this week
      {goal.reached && <span className="delta-up">, goal reached</span>}
    </Fact>
  )
}

/** Says what keeps the streak while today doesn't count yet. */
function Streak({ streak }: { streak: Insights['streak'] }) {
  if (streak.current === 0) return null
  return (
    <Fact value={`${streak.current.toLocaleString()}-day`}>
      streak{!streak.today_done && `, ${Math.round(streak.threshold / 60)} minutes today keeps it`}
    </Fact>
  )
}

function recordValue(r: InsightRecord) {
  if (r.unit === 'seconds') return duration(r.value)
  if (r.unit === 'days') return plural(r.value, 'day')
  return String(r.value)
}
