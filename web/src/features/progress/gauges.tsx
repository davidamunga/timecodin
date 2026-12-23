import { Hint } from '../../components/ui/hint'
import { ProgressBar } from '../../components/ui/progress-bar'
import type { Insights } from '../../lib/api'
import { projectColors, rankSegments } from '../../lib/colors'
import { duration, plural } from '../../lib/format'
import { GoalRing } from './goal-ring'

/** The week's goal, the streak and focus side by side, then each project's own goal. */
export function Gauges({ insights: n }: { insights: Insights }) {
  const colors = projectColors(rankSegments(n.week.flatMap((d) => d.segments)))
  return (
    <section className="section pr-gauges" aria-label="Goal, streak and focus">
      <div className="gauges">
        <GoalRing goal={n.goal} />
        <StreakGauge streak={n.streak} />
        <FocusGauge focus={n.focus} />
      </div>
      {n.project_goals.length > 0 && (
        <ul className="project-goals" aria-label="Project goals this week">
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
    </section>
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
        <span className="sr-only">{streak.current.toLocaleString()}-day streak</span>
        <span className="contents" aria-hidden>
          {streak.current.toLocaleString()}
          <small>{streak.current === 1 ? 'day' : 'days'}</small>
        </span>
      </p>
      <div className="gauge-label">
        <span className="gauge-title">Streak</span>
        <span className="gauge-sub">{note}</span>
        <span className="freezes">
          {[0, 1].map((i) => (
            <i key={i} className={i < streak.freezes ? 'freeze on' : 'freeze'} />
          ))}
          <Hint
            className="small muted ms-0.5"
            text="A freeze covers one missed day. You earn one for each week of streak, up to two."
          >
            {streak.freezes === 0
              ? `freeze in ${plural(streak.next_freeze_in, 'day')}`
              : `${plural(streak.freezes, 'freeze')} ready`}
          </Hint>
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
        <span className="gauge-title">
          <Hint text={`An unbroken run of ${focus.min_seconds / 60}+ minutes on one project.`}>Focus sessions</Hint>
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
