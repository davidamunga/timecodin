import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Input } from '@ui-sdk/react/input'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { api, ApiError, TZ, type Insights, type PrefsChange } from '../lib/api'
import { duration } from '../lib/format'
import { insightsQuery } from './Now'
import { LinesSkeleton } from './Loading'

export const prefsQuery = { queryKey: ['prefs'], queryFn: api.prefs }

const message = (err: unknown) => (err instanceof ApiError ? err.message : 'Something went wrong')

/** Saves a preference change and refreshes everything that reads it. */
export function useSavePrefs() {
  const qc = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const save = async (change: PrefsChange) => {
    setError(null)
    try {
      qc.setQueryData(['prefs'], await api.setPrefs(change))
      await qc.invalidateQueries({ queryKey: insightsQuery.queryKey })
      return true
    } catch (err) {
      setError(message(err))
      return false
    }
  }
  return { save, error }
}

/** Hours as typed ("1.5", "12") to whole minutes, or null when not a number. */
function minutes(text: string) {
  const h = Number(text.replace(',', '.'))
  return Number.isFinite(h) && h >= 0 ? Math.round(h * 60) : null
}

/** The "Goals and streak" settings: weekly target, weekends, project goals. */
export function GoalSettings() {
  const q = useQuery(prefsQuery)
  const { save, error } = useSavePrefs()
  const [goal, setGoal] = useState<string | null>(null)
  const p = q.data
  if (!p) return <LinesSkeleton />
  const goals = Object.entries(p.project_goals).sort(([a], [b]) => a.localeCompare(b))
  const shown = goal ?? (p.weekly_goal_minutes ? String(p.weekly_goal_minutes / 60) : '')

  return (
    <>
      <div className="setting">
        <div>
          <h3>Weekly goal</h3>
          <p>Hours you want to code each week. The ring on your overview fills toward it and shows whether you're on pace.</p>
        </div>
        <form
          className="setting-control inline-form"
          onSubmit={async (e) => {
            e.preventDefault()
            const m = minutes(shown || '0')
            if (m === null) return
            if (await save({ weekly_goal_minutes: m })) setGoal(null)
          }}
        >
          <Input inputMode="decimal" value={shown} placeholder="No goal" aria-label="Weekly goal in hours" onChange={(e) => setGoal(e.currentTarget.value)} style={{ width: '7rem' }} />
          <span className="muted small">hours</span>
          <button type="submit" className="btn btn-sm" disabled={goal === null}>
            Save
          </button>
        </form>
      </div>
      <div className="setting">
        <div>
          <h3>Weekends off</h3>
          <p>Saturdays and Sundays won't break your streak, and won't add to it either.</p>
        </div>
        <div className="setting-control">
          <label className="switch-line">
            <Switch checked={p.weekends_off} onCheckedChange={(v) => save({ weekends_off: v })}>
              <SwitchThumb />
            </Switch>
            {p.weekends_off ? 'On' : 'Off'}
          </label>
        </div>
      </div>
      <div className="setting">
        <div>
          <h3>Project goals</h3>
          <p>Weekly hours for one project. Set them from a project's page.</p>
        </div>
        <div className="setting-control">
          {goals.length === 0 ? (
            <p className="muted small" style={{ margin: 0 }}>
              None yet.
            </p>
          ) : (
            <ul className="goal-list">
              {goals.map(([project, mins]) => (
                <li key={project}>
                  <span>{project}</span>
                  <span className="num muted small">{duration(mins * 60)} a week</span>
                  <button type="button" className="linklike small" onClick={() => save({ project_goal: { project, weekly_minutes: 0 } })}>
                    Remove
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
      {error && (
        <p role="alert" className="field-error">
          {error}
        </p>
      )}
    </>
  )
}

/** A project's weekly goal on its page: progress, or a prompt to set one. */
export function ProjectGoalCard({ project }: { project: string }) {
  const q = useQuery(insightsQuery)
  const { save, error } = useSavePrefs()
  const [editing, setEditing] = useState(false)
  const [text, setText] = useState('')
  const g = (q.data as Insights | undefined)?.project_goals.find((x) => x.project === project)

  const form = (
    <form
      className="inline-form"
      onSubmit={async (e) => {
        e.preventDefault()
        const m = minutes(text)
        if (m === null) return
        if (await save({ project_goal: { project, weekly_minutes: m } })) setEditing(false)
      }}
    >
      <Input autoFocus inputMode="decimal" value={text} placeholder="Hours" aria-label={`Weekly hours for ${project}`} onChange={(e) => setText(e.currentTarget.value)} style={{ width: '6rem' }} />
      <span className="muted small">hours a week</span>
      <button type="submit" className="btn btn-sm">
        Save
      </button>
      <button type="button" className="linklike small muted" onClick={() => setEditing(false)}>
        Cancel
      </button>
    </form>
  )

  if (!q.data) return null
  if (!g) {
    return (
      <div className="project-goal empty">
        {editing ? (
          form
        ) : (
          <button
            type="button"
            className="linklike small muted"
            onClick={() => {
              setText('')
              setEditing(true)
            }}
          >
            Set a weekly goal for {project}
          </button>
        )}
        {error && <span className="field-error">{error}</span>}
      </div>
    )
  }
  const pct = Math.min(100, (g.done / g.target) * 100)
  const left = g.target - g.done
  return (
    <div className="project-goal">
      <div className="ms-row">
        <span>
          <b className="num">{duration(g.done)}</b>
          <span className="muted"> of {duration(g.target)} this week</span>
        </span>
        <span className="small muted">
          {g.reached ? 'Reached' : `${duration(left)} to go`}
          {' · '}
          <button
            type="button"
            className="linklike"
            onClick={() => {
              setText(String(+(g.target / 3600).toFixed(2)))
              setEditing(true)
            }}
          >
            Change
          </button>
        </span>
      </div>
      <div className={g.reached ? 'ms-bar reached' : 'ms-bar'} role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(pct)} aria-label={`Weekly goal for ${project}`}>
        <i style={{ width: `${pct}%` }} />
      </div>
      {editing && form}
      {error && <span className="field-error">{error}</span>}
    </div>
  )
}

/** The Monday digest: where it posts, whether it's on, and a test send. */
export function DigestSettings() {
  const q = useQuery(prefsQuery)
  const { save, error } = useSavePrefs()
  const [url, setUrl] = useState('')
  const [test, setTest] = useState<{ state: 'idle' | 'sending' | 'sent' } | { state: 'error'; message: string }>({ state: 'idle' })
  const p = q.data
  if (!p) return null

  return (
    <>
      <div className="setting">
        <div>
          <h3>Webhook</h3>
          <p>
            A Slack, Discord or Mattermost incoming webhook. Every Monday at 9 AM your time it gets last week: hours, goal, top projects, focus, streak and
            new records.
          </p>
        </div>
        <form
          className="setting-control"
          style={{ display: 'grid', gap: '0.6rem' }}
          onSubmit={async (e) => {
            e.preventDefault()
            if (await save({ digest_url: url.trim(), timezone: TZ, ...(url.trim() ? { digest_enabled: true } : {}) })) setUrl('')
          }}
        >
          {p.digest_host && (
            <p className="small" style={{ margin: 0 }}>
              Posting to <b>{p.digest_host}</b>
            </p>
          )}
          <div className="inline-form">
            <Input
              type="url"
              value={url}
              placeholder={p.digest_host ? 'Replace with another address' : 'https://hooks.slack.com/services/…'}
              aria-label="Webhook address"
              onChange={(e) => setUrl(e.currentTarget.value)}
              style={{ flex: '1 1 16rem' }}
            />
            <button type="submit" className="btn btn-sm" disabled={!url.trim()}>
              Save
            </button>
          </div>
          {p.digest_host && (
            <button type="button" className="linklike small muted" style={{ justifySelf: 'start' }} onClick={() => save({ digest_url: '' })}>
              Remove webhook
            </button>
          )}
        </form>
      </div>
      {p.digest_host && (
        <div className="setting">
          <div>
            <h3>Send the digest</h3>
            <p>Pause it any time; the address is kept. A test sends last week's digest now.</p>
          </div>
          <div className="setting-control" style={{ display: 'grid', gap: '0.7rem' }}>
            <label className="switch-line">
              <Switch checked={p.digest_enabled} onCheckedChange={(v) => save({ digest_enabled: v, timezone: TZ })}>
                <SwitchThumb />
              </Switch>
              {p.digest_enabled ? 'Every Monday' : 'Paused'}
            </label>
            <div className="inline-form">
              <button
                type="button"
                className="btn btn-sm"
                disabled={test.state === 'sending'}
                onClick={async () => {
                  setTest({ state: 'sending' })
                  try {
                    await api.digestTest()
                    setTest({ state: 'sent' })
                  } catch (err) {
                    setTest({ state: 'error', message: message(err) })
                  }
                }}
              >
                {test.state === 'sending' ? 'Sending…' : 'Send a test'}
              </button>
              {test.state === 'sent' && <span className="small muted">Sent. Check your channel.</span>}
              {test.state === 'error' && <span className="field-error">{test.message}</span>}
            </div>
          </div>
        </div>
      )}
      {p.digest_host && p.digest_enabled && (
        <div className="setting">
          <div>
            <h3>Behind-pace heads-up</h3>
            <p>
              On Thursday at 9 AM, if your weekly or project goals are an hour or more behind pace, the same webhook gets a short note with what it takes
              to catch up. Weeks on track send nothing.
            </p>
          </div>
          <div className="setting-control">
            <label className="switch-line">
              <Switch checked={p.goal_alerts} onCheckedChange={(v) => save({ goal_alerts: v })}>
                <SwitchThumb />
              </Switch>
              {p.goal_alerts ? 'On Thursdays' : 'Off'}
            </label>
            {p.weekly_goal_minutes === 0 && Object.keys(p.project_goals).length === 0 && (
              <span className="small muted">Set a goal above for this to have something to watch.</span>
            )}
          </div>
        </div>
      )}
      {error && (
        <p role="alert" className="field-error">
          {error}
        </p>
      )}
    </>
  )
}
