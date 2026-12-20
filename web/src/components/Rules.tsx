import { useMemo, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Input } from '@ui-sdk/react/input'
import { api, ApiError, type ManualEntry, type Rule, type RuleKind } from '../lib/api'
import { duration } from '../lib/format'
import { LinesSkeleton } from './Loading'

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`
const message = (err: unknown) => (err instanceof ApiError ? err.message : 'Something went wrong')

/** Everything that reads time changes when rules or entries change. */
function useRefresh() {
  const qc = useQueryClient()
  return () =>
    qc.invalidateQueries({
      predicate: (q) => ['rules', 'entries', 'insights', 'summaries', 'project', 'projects', 'public'].includes(String(q.queryKey[0])),
    })
}

/** The same matching the server does for project names, for a live preview. */
function projectMatcher(pattern: string) {
  const body = pattern
    .trim()
    .split('')
    .map((c) => (c === '*' ? '.*' : c === '?' ? '.' : c.replace(/[.+^${}()|[\]\\]/g, '\\$&')))
    .join('')
  return new RegExp(`^${body}$`, 'i')
}

const KINDS: { kind: RuleKind; label: string; hint: string }[] = [
  { kind: 'rename', label: 'Rename or merge', hint: 'Show a project under another name. Point several at one name to merge them.' },
  { kind: 'ignore_project', label: 'Hide a project', hint: 'Its time stops counting anywhere: charts, goals, leaderboards.' },
  { kind: 'ignore_path', label: 'Hide files', hint: 'Time on matching files stops counting. Use * within a folder and ** across folders.' },
]

function describe(r: Rule) {
  if (r.kind === 'rename')
    return (
      <>
        <code>{r.match}</code> shows as <b>{r.target}</b>
      </>
    )
  if (r.kind === 'ignore_project')
    return (
      <>
        Hide project <code>{r.match}</code>
      </>
    )
  return (
    <>
      Hide files <code>{r.match}</code>
    </>
  )
}

/** Rename, merge and hide rules. They change how time is shown, never the
 * stored data, so removing a rule brings everything back. */
export function ProjectRules() {
  const q = useQuery({ queryKey: ['rules'], queryFn: api.rules })
  const refresh = useRefresh()
  const [kind, setKind] = useState<RuleKind>('rename')
  const [match, setMatch] = useState('')
  const [target, setTarget] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const preview = useMemo(() => {
    if (!q.data || !match.trim() || kind === 'ignore_path') return null
    const re = projectMatcher(match)
    return q.data.projects.filter((p) => re.test(p.name)).map((p) => p.name)
  }, [q.data, match, kind])

  if (!q.data) return <LinesSkeleton />
  const { rules, projects } = q.data
  const renamed = projects.filter((p) => p.shown !== p.name || p.hidden)

  const add = async (e: { preventDefault(): void }) => {
    e.preventDefault()
    setError(null)
    setBusy(true)
    try {
      await api.addRule({ kind, match: match.trim(), target: kind === 'rename' ? target.trim() : undefined })
      setMatch('')
      setTarget('')
      await refresh()
    } catch (err) {
      setError(message(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <div className="setting">
        <div>
          <h3>Add a rule</h3>
          <p>{KINDS.find((k) => k.kind === kind)?.hint} Rules apply to all your history and never change the stored data.</p>
        </div>
        <form className="setting-control" onSubmit={add}>
          <div className="chips" role="radiogroup" aria-label="Rule type">
            {KINDS.map((k) => (
              <button key={k.kind} type="button" role="radio" aria-checked={kind === k.kind} className={kind === k.kind ? 'chip on' : 'chip'} onClick={() => setKind(k.kind)}>
                {k.label}
              </button>
            ))}
          </div>
          <Input
            value={match}
            onChange={(e) => setMatch(e.currentTarget.value)}
            placeholder={kind === 'ignore_path' ? 'node_modules/  or  **/*.lock' : 'timecodin-*'}
            aria-label={kind === 'ignore_path' ? 'File pattern' : 'Project name or pattern'}
            list={kind === 'ignore_path' ? undefined : 'rule-projects'}
          />
          <datalist id="rule-projects">
            {projects.map((p) => (
              <option key={p.name} value={p.name} />
            ))}
          </datalist>
          {kind === 'rename' && <Input value={target} onChange={(e) => setTarget(e.currentTarget.value)} placeholder="Show as" aria-label="New project name" />}
          {preview && (
            <p className="small muted" style={{ margin: 0 }}>
              {preview.length === 0 ? 'Matches none of your projects yet.' : `Matches ${preview.slice(0, 6).join(', ')}${preview.length > 6 ? ` and ${preview.length - 6} more` : ''}.`}
            </p>
          )}
          <div className="inline-form">
            <button type="submit" className="btn btn-sm" disabled={busy || !match.trim() || (kind === 'rename' && !target.trim())}>
              Add rule
            </button>
            {error && <span className="field-error">{error}</span>}
          </div>
        </form>
      </div>
      <div className="setting">
        <div>
          <h3>Your rules</h3>
          <p>
            {renamed.length > 0
              ? `${plural(renamed.filter((p) => !p.hidden).length, 'project name')} changed, ${renamed.filter((p) => p.hidden).length} hidden.`
              : 'None yet. Names come straight from your editor.'}
          </p>
        </div>
        <div className="setting-control">
          {rules.length > 0 && (
            <ul className="goal-list rule-list">
              {rules.map((r) => (
                <li key={r.id}>
                  <span>{describe(r)}</span>
                  <button
                    type="button"
                    className="linklike small"
                    onClick={async () => {
                      try {
                        await api.deleteRule(r.id)
                        await refresh()
                      } catch (err) {
                        setError(message(err))
                      }
                    }}
                  >
                    Remove
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </>
  )
}

const pad = (n: number) => String(n).padStart(2, '0')
const localDay = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
const when = new Intl.DateTimeFormat(undefined, { weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' })

/** Time typed in by hand. It counts toward totals and goals, but never as
 * a focus session, and replaces any tracked time it overlaps. */
export function ManualTime() {
  const q = useQuery({ queryKey: ['entries'], queryFn: api.entries })
  const projects = useQuery({ queryKey: ['projects'], queryFn: api.projects })
  const refresh = useRefresh()
  const now = new Date()
  const [day, setDay] = useState(localDay(now))
  const [from, setFrom] = useState(`${pad(Math.max(0, now.getHours() - 1))}:00`)
  const [hours, setHours] = useState('1')
  const [project, setProject] = useState('')
  const [note, setNote] = useState('')
  const [error, setError] = useState<string | null>(null)

  const add = async (e: { preventDefault(): void }) => {
    e.preventDefault()
    setError(null)
    const start = new Date(`${day}T${from}`)
    const minutes = Math.round(Number(hours.replace(',', '.')) * 60)
    if (Number.isNaN(start.getTime()) || !Number.isFinite(minutes)) {
      setError('Check the date, time and hours')
      return
    }
    try {
      await api.addEntry({ start: start.getTime() / 1000, minutes, project: project.trim(), note: note.trim() })
      setNote('')
      await refresh()
    } catch (err) {
      setError(message(err))
    }
  }

  const entries = [...(q.data?.data ?? [])].reverse()
  return (
    <>
      <div className="setting">
        <div>
          <h3>Add time</h3>
          <p>For pairing, reviews in the browser, or work away from your editor. It counts toward totals and goals, never as focus, and replaces tracked time it overlaps.</p>
        </div>
        <form className="setting-control" onSubmit={add}>
          <div className="inline-form">
            <Input type="date" value={day} max={localDay(now)} onChange={(e) => setDay(e.currentTarget.value)} aria-label="Day" style={{ width: '10rem' }} />
            <Input type="time" value={from} onChange={(e) => setFrom(e.currentTarget.value)} aria-label="Start time" style={{ width: '7rem' }} />
            <Input inputMode="decimal" value={hours} onChange={(e) => setHours(e.currentTarget.value)} aria-label="Hours" style={{ width: '4.5rem' }} />
            <span className="muted small">hours</span>
          </div>
          <Input value={project} onChange={(e) => setProject(e.currentTarget.value)} placeholder="Project" aria-label="Project" list="entry-projects" />
          <datalist id="entry-projects">
            {(projects.data ?? []).map((p) => (
              <option key={p} value={p} />
            ))}
          </datalist>
          <Input value={note} onChange={(e) => setNote(e.currentTarget.value)} placeholder="Note (optional)" aria-label="Note" />
          <div className="inline-form">
            <button type="submit" className="btn btn-sm" disabled={!project.trim()}>
              Add time
            </button>
            {error && <span className="field-error">{error}</span>}
          </div>
        </form>
      </div>
      {entries.length > 0 && (
        <div className="setting">
          <div>
            <h3>Last 30 days</h3>
            <p>Entries show striped on your timelines.</p>
          </div>
          <ul className="setting-control goal-list entry-list">
            {entries.map((m: ManualEntry) => (
              <li key={m.id}>
                <span>
                  {m.project}
                  {m.note && <span className="muted"> · {m.note}</span>}
                  <br />
                  <span className="muted small">{when.format(m.start * 1000)}</span>
                </span>
                <span className="num small">{duration(m.duration)}</span>
                <button
                  type="button"
                  className="linklike small"
                  onClick={async () => {
                    await api.deleteEntry(m.id)
                    await refresh()
                  }}
                >
                  Remove
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </>
  )
}
