import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { InputBase } from '@/components/base/input/input'
import { FormError } from '../../components/ui/feedback'
import { useMoment } from '../../hooks/use-moment'
import { useSavePrefs } from '../../hooks/use-prefs'
import type { Insights } from '../../lib/api'
import { duration, minutesFromHours } from '../../lib/format'
import { meQuery } from '../../lib/queries'

type Goal = Insights['goal']

/** The week's goal as a ring, with a tick where an even pace would be. */
export function GoalRing({ goal }: { goal: Goal }) {
  const [editing, setEditing] = useState(false)
  const has = goal.target > 0
  const ahead = goal.reached || goal.done >= goal.expect
  return (
    <div className="gauge">
      <Ring goal={goal} />
      <div className="gauge-label">
        <span className="gauge-title">Weekly goal</span>
        {editing ? (
          <GoalForm target={goal.target} onSaved={() => setEditing(false)} />
        ) : (
          <LinkButton
            variant="secondary"
            size="small"
            className="gauge-sub"
            onClick={() => setEditing(true)}
            title={has ? 'Change the goal' : undefined}
          >
            {has ? `${duration(goal.done)} of ${duration(goal.target)}` : 'Set a goal'}
          </LinkButton>
        )}
        {has && !editing && (
          <span className={ahead ? 'small delta-up' : 'small muted'}>
            {goal.reached ? 'Reached' : ahead ? 'Ahead of pace' : `${duration(goal.expect - goal.done)} behind pace`}
          </span>
        )}
      </div>
    </div>
  )
}

const R = 30
const AROUND = 2 * Math.PI * R

function Ring({ goal }: { goal: Goal }) {
  const has = goal.target > 0
  const { data: me } = useQuery(meQuery)
  const { ref, moment } = useMoment(
    `goal.${me?.username ?? ''}`,
    has && goal.reached ? goal.week_of : null,
    (last) => last !== goal.week_of,
  )
  const share = has ? Math.min(1, goal.done / goal.target) : 0
  const pace = has ? Math.min(1, goal.expect / goal.target) : 0
  const percent = `${Math.round(share * 100)}%`
  return (
    <svg
      viewBox="0 0 76 76"
      ref={ref}
      data-moment={moment}
      className="goal-ring"
      role="img"
      aria-label={has ? `${percent} of the weekly goal` : 'No weekly goal'}
    >
      <circle cx="38" cy="38" r={R} className="ring-track" />
      {has && (
        <circle
          cx="38"
          cy="38"
          r={R}
          className={goal.reached ? 'ring-fill ring-done' : 'ring-fill'}
          strokeDasharray={`${share * AROUND} ${AROUND}`}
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
        {has ? percent : '—'}
      </text>
    </svg>
  )
}

function GoalForm({ target, onSaved }: { target: number; onSaved: () => void }) {
  const [hours, setHours] = useState('')
  const [invalid, setInvalid] = useState(false)
  const save = useSavePrefs(onSaved)
  return (
    <form
      className="goal-form"
      onSubmit={(e) => {
        e.preventDefault()
        const minutes = minutesFromHours(hours)
        const ok = minutes !== null && minutes <= 100 * 60
        setInvalid(!ok)
        if (ok) save.run({ weekly_goal_minutes: minutes })
      }}
    >
      <InputBase
        size="small"
        fieldClassName="w-16"
        autoFocus
        inputMode="decimal"
        aria-label="Hours a week"
        value={hours}
        onChange={(e) => setHours(e.currentTarget.value)}
        placeholder={target > 0 ? String(target / 3600) : '15'}
      />
      <span className="small muted">h</span>
      <Button type="submit" variant="secondary" size="small" disabled={save.busy}>
        Save
      </Button>
      <FormError>{invalid ? '0 to 100 hours' : save.error}</FormError>
    </form>
  )
}
