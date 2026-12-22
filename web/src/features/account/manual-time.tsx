import { useQuery } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { LinkButton } from '@/components/base/buttons/link-button'
import { InputBase } from '@/components/base/input/input'
import { FormError, LoadError } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api, type ManualEntry } from '../../lib/api'
import { duration, minutesFromHours } from '../../lib/format'
import { dayString } from '../../lib/period'
import { entriesQuery, projectNamesQuery, timeKeys } from '../../lib/queries'

const when = new Intl.DateTimeFormat(undefined, {
  weekday: 'short',
  month: 'short',
  day: 'numeric',
  hour: 'numeric',
  minute: '2-digit',
})
const anHourAgo = () => `${String(Math.max(0, new Date().getHours() - 1)).padStart(2, '0')}:00`

/** Time typed in by hand. It counts toward totals and goals, but never as
 * a focus session, and replaces any tracked time it overlaps. */
export function ManualTime() {
  const q = useQuery(entriesQuery)
  const entries = [...(q.data?.data ?? [])].reverse()
  return (
    <>
      <Setting
        title="Add time"
        about="For pairing, reviews in the browser, or work away from your editor. It counts toward totals and goals, never as focus, and replaces tracked time it overlaps."
      >
        <AddTime />
      </Setting>
      {q.isError && <LoadError what="your entries" error={q.error} onRetry={q.refetch} />}
      {entries.length > 0 && (
        <Setting title="Last 30 days" about="Entries show striped on your timelines.">
          <Entries entries={entries} />
        </Setting>
      )}
    </>
  )
}

function AddTime() {
  const projectsId = useId()
  const projects = useQuery(projectNamesQuery)
  const today = dayString(new Date())
  const [day, setDay] = useState(today)
  const [from, setFrom] = useState(anHourAgo)
  const [hours, setHours] = useState('1')
  const [project, setProject] = useState('')
  const [note, setNote] = useState('')
  const start = new Date(`${day}T${from}`).getTime() / 1000
  const minutes = minutesFromHours(hours)
  const add = useAction(api.addEntry, { onSuccess: () => setNote(''), refresh: timeKeys })
  const [invalid, setInvalid] = useState(false)
  return (
    <form
      className="stack"
      onSubmit={(e) => {
        e.preventDefault()
        const bad = Number.isNaN(start) || minutes === null
        setInvalid(bad)
        if (!bad) add.run({ start, minutes, project: project.trim(), note: note.trim() })
      }}
    >
      <div className="inline-form">
        <InputBase
          type="date"
          value={day}
          max={today}
          onChange={(e) => setDay(e.currentTarget.value)}
          aria-label="Day"
          fieldClassName="w-40"
        />
        <InputBase
          type="time"
          value={from}
          onChange={(e) => setFrom(e.currentTarget.value)}
          aria-label="Start time"
          fieldClassName="w-28"
        />
        <InputBase
          inputMode="decimal"
          value={hours}
          onChange={(e) => setHours(e.currentTarget.value)}
          aria-label="Hours"
          fieldClassName="w-18"
        />
        <span className="muted small">hours</span>
      </div>
      <InputBase
        value={project}
        onChange={(e) => setProject(e.currentTarget.value)}
        placeholder="Project"
        aria-label="Project"
        list={projectsId}
      />
      <datalist id={projectsId}>
        {(projects.data ?? []).map((p) => (
          <option key={p} value={p} />
        ))}
      </datalist>
      <InputBase
        value={note}
        onChange={(e) => setNote(e.currentTarget.value)}
        placeholder="Note (optional)"
        aria-label="Note"
      />
      <div className="actions">
        <Button type="submit" variant="secondary" disabled={add.busy || !project.trim()}>
          Add time
        </Button>
        <FormError>{invalid ? 'Check the date, time and hours' : add.error}</FormError>
      </div>
    </form>
  )
}

function Entries({ entries }: { entries: ManualEntry[] }) {
  const remove = useAction(api.deleteEntry, { refresh: timeKeys })
  return (
    <>
      <ul className="goal-list entry-list">
        {entries.map((m) => (
          <li key={m.id}>
            <span>
              {m.project}
              {m.note && <span className="muted"> · {m.note}</span>}
              <span className="muted small block">{when.format(m.start * 1000)}</span>
            </span>
            <span className="num small">{duration(m.duration)}</span>
            <LinkButton
              variant="secondary"
              size="small"
              aria-label={`Remove ${duration(m.duration)} on ${m.project}, ${when.format(m.start * 1000)}`}
              disabled={remove.busy}
              onClick={() => remove.run(m.id)}
            >
              Remove
            </LinkButton>
          </li>
        ))}
      </ul>
      <FormError>{remove.error}</FormError>
    </>
  )
}
