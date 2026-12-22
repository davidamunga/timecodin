import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ButtonLink, buttonStyles } from '@/components/base/buttons/button'
import { cx } from '@/utils/cx'
import { FormError, FormNote } from '../../components/ui/feedback'
import { Setting } from '../../components/ui/setting'
import { useAction } from '../../hooks/use-action'
import { api } from '../../lib/api'
import { at } from '../../lib/format'
import { dataStatsQuery } from '../../lib/queries'

export function YourData() {
  return (
    <>
      <Import />
      <Export />
    </>
  )
}

type ImportResult = Awaited<ReturnType<typeof api.importData>>

/** What an import did, in a sentence per kind of thing it read. */
function describeImport(r: ImportResult) {
  const n = (v: number) => v.toLocaleString()
  const why = [r.duplicates && `${n(r.duplicates)} already here`, r.invalid && `${n(r.invalid)} incomplete`]
    .filter(Boolean)
    .join(', ')
  const also = (label: string, x?: { added: number; skipped: number }) =>
    x &&
    x.added + x.skipped > 0 &&
    `${label}: added ${n(x.added)}${x.skipped ? `, ${n(x.skipped)} already here or not valid` : ''}.`
  return [
    r.read > 0 &&
      `Read ${n(r.read)} heartbeats: added ${n(r.stored)}${r.skipped ? `, skipped ${n(r.skipped)} (${why})` : ''}.`,
    also('Rules', r.rules),
    also('Manual entries', r.manual_entries),
    also('Agent events', r.agent_events),
  ]
    .filter(Boolean)
    .join(' ')
}

function Import() {
  const qc = useQueryClient()
  // Every chart may change. Don't hold the result back for them.
  const load = useAction(api.importData, { onSuccess: () => void qc.invalidateQueries() })
  return (
    <Setting
      title="Import from WakaTime"
      about={
        <p>
          Bring your history with you. On wakatime.com go to Settings, Account, <i>Export my data</i>, choose
          heartbeats, and upload the file here. A TimeCodin export works too, and brings its project rules, manual time
          and agent activity along. Importing the same file twice adds nothing.
        </p>
      }
    >
      <label
        className={cx(
          buttonStyles.base,
          buttonStyles.size.medium,
          buttonStyles.variant.secondary,
          'file-button self-start px-3',
        )}
        aria-disabled={load.busy}
      >
        {load.busy ? 'Importing…' : 'Choose file'}
        <input
          type="file"
          className="sr-only"
          accept=".json,application/json"
          disabled={load.busy}
          onChange={(e) => {
            const file = e.currentTarget.files?.[0]
            e.currentTarget.value = ''
            if (file) load.run(file)
          }}
        />
      </label>
      <FormNote>{load.data && describeImport(load.data)}</FormNote>
      <FormError>{load.error}</FormError>
    </Setting>
  )
}

function Export() {
  const { data } = useQuery(dataStatsQuery)
  const have = data?.heartbeats
    ? `${data.heartbeats.toLocaleString()} heartbeats, ${at.date(data.first)} to ${at.date(data.last)}.`
    : data
      ? 'Nothing recorded yet.'
      : ''
  return (
    <Setting
      title="Export"
      about={`${have} Download everything as one JSON file you can keep, inspect, or import into another TimeCodin server: heartbeats, project rules, manual time and coding agent activity.`}
    >
      <ButtonLink variant="secondary" className="self-start" href="/api/account/export" download>
        Download export
      </ButtonLink>
    </Setting>
  )
}
