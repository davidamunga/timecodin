import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { InputBase } from '@/components/base/input/input'
import { FormError } from '../../components/ui/feedback'
import { ProgressBar } from '../../components/ui/progress-bar'
import { useSavePrefs } from '../../hooks/use-prefs'
import { duration, minutesFromHours } from '../../lib/format'
import { insightsQuery } from '../../lib/queries'

/** Your own weekly goal for one project, on that project's page. */
export function ProjectGoal({ project }: { project: string }) {
  const { data } = useQuery(insightsQuery)
  const [editing, setEditing] = useState(false)
  if (!data) return <div className="project-goal empty" />
  const g = data.project_goals.find((x) => x.project === project)
  const form = (
    <GoalForm
      project={project}
      hours={g ? String(+(g.target / 3600).toFixed(2)) : ''}
      onClose={() => setEditing(false)}
    />
  )

  if (!g)
    return (
      <div className="project-goal empty">
        {editing ? (
          form
        ) : (
          <LinkButton variant="secondary" size="small" onClick={() => setEditing(true)}>
            Set a weekly goal for {project}
          </LinkButton>
        )}
      </div>
    )

  return (
    <div className="project-goal">
      <div className="ms-row">
        <span>
          <b className="num">{duration(g.done)}</b>
          <span className="muted"> of {duration(g.target)} this week</span>
        </span>
        <span className="small muted">
          {g.reached ? 'Reached' : `${duration(g.target - g.done)} to go`}
          {' · '}
          <LinkButton variant="secondary" size="small" onClick={() => setEditing(true)}>
            Change<span className="sr-only"> the weekly goal</span>
          </LinkButton>
        </span>
      </div>
      <ProgressBar label={`Weekly goal for ${project}`} value={g.done} max={g.target} reached={g.reached} />
      {editing && form}
    </div>
  )
}

function GoalForm({ project, hours, onClose }: { project: string; hours: string; onClose: () => void }) {
  const [text, setText] = useState(hours)
  const save = useSavePrefs(onClose)
  const minutes = minutesFromHours(text)
  return (
    <form
      className="inline-form"
      onSubmit={(e) => {
        e.preventDefault()
        if (minutes !== null) save.run({ project_goal: { project, weekly_minutes: minutes } })
      }}
    >
      <InputBase
        autoFocus
        inputMode="decimal"
        value={text}
        placeholder="Hours"
        aria-label={`Weekly hours for ${project}`}
        onChange={(e) => setText(e.currentTarget.value)}
        fieldClassName="w-24"
      />
      <span className="muted small">hours a week</span>
      <Button type="submit" variant="secondary" disabled={save.busy}>
        Save
      </Button>
      <LinkButton variant="secondary" size="small" onClick={onClose}>
        Cancel
      </LinkButton>
      <FormError>{minutes === null ? 'Enter a number of hours.' : save.error}</FormError>
    </form>
  )
}
