import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { InputBase } from '@/components/base/input/input'
import { LinesSkeleton } from '../../components/loading'
import { FormError, LoadError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { SwitchField } from '../../components/ui/switch-field'
import { useSavePrefs } from '../../hooks/use-prefs'
import { duration, minutesFromHours } from '../../lib/format'
import { prefsQuery } from '../../lib/queries'

/** Weekly target, weekends, and the goals set on project pages. */
export function GoalSettings() {
  const q = useQuery(prefsQuery)
  const save = useSavePrefs()
  if (q.isError) return <LoadError what="your goals" error={q.error} onRetry={q.refetch} />
  if (!q.data) return <LinesSkeleton />
  const p = { ...q.data, weekends_off: save.pending?.weekends_off ?? q.data.weekends_off }
  const goals = Object.entries(p.project_goals).sort(([a], [b]) => a.localeCompare(b))

  return (
    <>
      <WeeklyGoal key={p.weekly_goal_minutes} minutes={p.weekly_goal_minutes} />
      <Setting title="Weekends off" about="Saturdays and Sundays won't break your streak, and won't add to it either.">
        <SwitchField label="Weekends off" checked={p.weekends_off} onChange={(v) => save.run({ weekends_off: v })}>
          {p.weekends_off ? 'On' : 'Off'}
        </SwitchField>
      </Setting>
      <Setting title="Project goals" about="Weekly hours for one project. Set them from a project's page.">
        {goals.length === 0 ? (
          <p>None yet.</p>
        ) : (
          <ul className="goal-list">
            {goals.map(([project, mins]) => (
              <li key={project}>
                <span>{project}</span>
                <span className="num muted small">{duration(mins * 60)} a week</span>
                <LinkButton
                  variant="secondary"
                  size="small"
                  aria-label={`Remove the goal for ${project}`}
                  onClick={() => save.run({ project_goal: { project, weekly_minutes: 0 } })}
                >
                  Remove
                </LinkButton>
              </li>
            ))}
          </ul>
        )}
      </Setting>
      <FormError>{save.error}</FormError>
    </>
  )
}

function WeeklyGoal({ minutes }: { minutes: number }) {
  const saved = minutes ? String(minutes / 60) : ''
  const [text, setText] = useState(saved)
  const save = useSavePrefs()
  const next = minutesFromHours(text || '0')
  return (
    <Setting
      title="Weekly goal"
      about="Hours you want to code each week. The ring on your overview fills toward it and shows whether you're on pace."
    >
      <form
        className="inline-form"
        onSubmit={(e) => {
          e.preventDefault()
          if (next !== null) save.run({ weekly_goal_minutes: next })
        }}
      >
        <InputBase
          inputMode="decimal"
          value={text}
          placeholder="No goal"
          aria-label="Weekly goal in hours"
          onChange={(e) => setText(e.currentTarget.value)}
          fieldClassName="w-28"
        />
        <span className="muted small">hours</span>
        <Button type="submit" variant="secondary" disabled={text === saved || next === null || save.busy}>
          Save
        </Button>
      </form>
      <FormError>{next === null ? 'Enter a number of hours.' : save.error}</FormError>
    </Setting>
  )
}
