import { useMemo, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError, type Insights, type InsightRecord } from '../lib/api'
import { projectColors, rankSegments, type Colors } from '../lib/colors'
import { duration } from '../lib/format'
import { DayBar } from './DayBar'
import { NowSkeleton } from './Loading'

export const insightsQuery = { queryKey: ['insights'], queryFn: api.insights, refetchInterval: 60_000, staleTime: 30_000 }

/**
 * The top of the overview: how you are doing right now. Today as a timeline,
 * then the week's goal, the streak and focus, side by side. These are always
 * the viewer's own numbers, whichever organization is open.
 */
export function Now({ team }: { team: boolean }) {
  const q = useQuery(insightsQuery)
  const colors = useMemo(() => projectColors(rankSegments(q.data?.week.flatMap((d) => d.segments) ?? [])), [q.data])
  if (!q.data) return <NowSkeleton />
  const n = q.data
  const fresh = n.records.filter((r) => r.new)

  return (
    <section className="now" aria-label="You, right now">
      <TodayLine today={n.today} colors={colors} who={team ? 'You today' : 'Today'} />
      <div className="gauges">
        <GoalRing goal={n.goal} />
        <StreakGauge streak={n.streak} />
        <FocusGauge focus={n.focus} />
      </div>
      {n.project_goals.length > 0 && (
        <ul className="now-projects" aria-label="Project goals this week">
          {n.project_goals.map((g) => {
            const pct = Math.min(100, (g.done / g.target) * 100)
            return (
              <li key={g.project}>
                <div className="ms-row">
                  <span>{g.project}</span>
                  <span className="num small muted">
                    {duration(g.done)} / {duration(g.target)}
                  </span>
                </div>
                <div className={g.reached ? 'ms-bar reached' : 'ms-bar'} role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(pct)} aria-label={`${g.project} weekly goal`}>
                  <i style={{ width: `${pct}%`, background: g.reached ? undefined : colors(g.project) }} />
                </div>
              </li>
            )
          })}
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
      <div className="now-head">
        <span>
          {who} <b className="num">{duration(today.seconds)}</b>
        </span>
        <span className="muted small">
          {today.segments.length === 0
            ? 'Nothing yet'
            : `${projects.length} ${projects.length === 1 ? 'project' : 'projects'} · ${today.switches} ${today.switches === 1 ? 'switch' : 'switches'}`}
        </span>
      </div>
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

const R = 30
const C = 2 * Math.PI * R

/** The week's goal as a ring, with a tick where an even pace would be. */
function GoalRing({ goal }: { goal: Insights['goal'] }) {
  const qc = useQueryClient()
  const [editing, setEditing] = useState(false)
  const [hours, setHours] = useState('')
  const [error, setError] = useState<string | null>(null)
  const has = goal.target > 0
  const share = has ? Math.min(1, goal.done / goal.target) : 0
  const pace = has ? Math.min(1, goal.expect / goal.target) : 0
  const ahead = goal.done >= goal.expect

  const save = async (e: { preventDefault(): void }) => {
    e.preventDefault()
    const h = Number(hours)
    if (!Number.isFinite(h) || h < 0 || h > 100) return setError('0 to 100 hours')
    try {
      await api.setPrefs({ weekly_goal_minutes: Math.round(h * 60) })
      await qc.invalidateQueries({ queryKey: ['insights'] })
      qc.invalidateQueries({ queryKey: ['prefs'] })
      setEditing(false)
      setError(null)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Could not save')
    }
  }

  return (
    <div className="gauge">
      <svg viewBox="0 0 76 76" className="goal-ring" role="img" aria-label={has ? `${Math.round(share * 100)}% of the weekly goal` : 'No weekly goal'}>
        <circle cx="38" cy="38" r={R} className="ring-track" />
        {has && (
          <circle
            cx="38"
            cy="38"
            r={R}
            className={goal.reached ? 'ring-fill ring-done' : 'ring-fill'}
            strokeDasharray={`${share * C} ${C}`}
            transform="rotate(-90 38 38)"
          />
        )}
        {has && !goal.reached && (
          <line
            x1="38"
            y1={38 - R - 5}
            x2="38"
            y2={38 - R + 5}
            className="ring-pace"
            transform={`rotate(${pace * 360} 38 38)`}
          />
        )}
        <text x="38" y="42" textAnchor="middle" className="ring-text">
          {has ? `${Math.round(share * 100)}%` : '—'}
        </text>
      </svg>
      <div className="gauge-label">
        <span className="gauge-title">Weekly goal</span>
        {editing ? (
          <form onSubmit={save} className="goal-form">
            <input
              autoFocus
              inputMode="decimal"
              aria-label="Hours a week"
              value={hours}
              onChange={(e) => setHours(e.currentTarget.value)}
              placeholder={has ? String(goal.target / 3600) : '15'}
            />
            <span className="small muted">h</span>
            <button type="submit" className="btn btn-sm">
              Save
            </button>
            {error && <span className="field-error small">{error}</span>}
          </form>
        ) : has ? (
          <>
            <button type="button" className="gauge-sub linklike" onClick={() => setEditing(true)} title="Change the goal">
              {duration(goal.done)} of {duration(goal.target)}
            </button>
            <span className={goal.reached || ahead ? 'small delta-up' : 'small muted'}>
              {goal.reached ? 'Reached' : ahead ? 'Ahead of pace' : `${duration(goal.expect - goal.done)} behind pace`}
            </span>
          </>
        ) : (
          <button type="button" className="gauge-sub linklike" onClick={() => setEditing(true)}>
            Set a goal
          </button>
        )}
      </div>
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
      <p className="gauge-big num" aria-label={`${streak.current}-day streak`}>
        {streak.current}
        <small>{streak.current === 1 ? 'day' : 'days'}</small>
      </p>
      <div className="gauge-label">
        <span className="gauge-title">Streak</span>
        <span className="gauge-sub">{note}</span>
        <span className="freezes" title="A freeze covers one missed day. You earn one for each week of streak, up to two.">
          {[0, 1].map((i) => (
            <i key={i} className={i < streak.freezes ? 'freeze on' : 'freeze'} />
          ))}
          <span className="small muted">
            {streak.freezes === 0
              ? `freeze in ${streak.next_freeze_in} ${streak.next_freeze_in === 1 ? 'day' : 'days'}`
              : `${streak.freezes} ${streak.freezes === 1 ? 'freeze' : 'freezes'} ready`}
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
      <p className="gauge-big num" aria-label={`${focus.today} focus sessions today`}>
        {focus.today}
        <small>today</small>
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

export function recordValue(r: InsightRecord) {
  if (r.unit === 'seconds') return duration(r.value)
  if (r.unit === 'days') return `${r.value} ${r.value === 1 ? 'day' : 'days'}`
  return String(r.value)
}
