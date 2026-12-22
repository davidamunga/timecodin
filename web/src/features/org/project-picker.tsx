import { useDebouncedValue } from '@tanstack/react-pacer'
import { useQuery } from '@tanstack/react-query'
import { useId, useMemo, useState } from 'react'
import { InputBase } from '@/components/base/input/input'
import { RowsSkeleton } from '../../components/loading'
import { LoadError } from '../../components/ui/feedback'
import { VirtualList } from '../../components/ui/virtual-list'
import type { Folder } from '../../lib/api'
import { projectNamesQuery } from '../../lib/queries'

/** Your projects and the folder each is in. With a folder selected, a click
 * files a project into it. */
export function ProjectPicker({
  folders,
  selected,
  onPick,
  canEdit,
}: {
  folders: Folder[]
  selected: Folder | null
  onPick: (name: string) => void
  canEdit: boolean
}) {
  const titleId = useId()
  const q = useQuery(projectNamesQuery)
  const [search, setSearch] = useState('')
  // Filtering is cheap, but a long list re-rendering on every keystroke is not.
  const [term] = useDebouncedValue(search, { wait: 150 })
  const homes = useMemo(() => new Map(folders.flatMap((f) => f.projects.map((p) => [p, f] as const))), [folders])
  const list = useMemo(() => {
    const t = term.trim().toLowerCase()
    return (q.data ?? []).filter((p) => p.toLowerCase().includes(t))
  }, [q.data, term])

  return (
    <section aria-labelledby={titleId}>
      <h2 id={titleId} className="pane-title">
        <span>Your projects</span>
        <span>
          {list.length}
          {term && ` of ${q.data?.length ?? 0}`}
        </span>
      </h2>
      <p className="small muted mb-3!" aria-live="polite">
        {!canEdit
          ? 'Only admins can file projects.'
          : selected
            ? `Click a project to file it into “${selected.name}”.`
            : 'Choose “File into” on a folder, then click projects here.'}
      </p>
      <InputBase
        type="search"
        aria-label="Filter projects"
        placeholder="Filter projects…"
        value={search}
        onChange={(e) => setSearch(e.currentTarget.value)}
      />
      {q.isPending ? (
        <RowsSkeleton rows={5} label="Loading projects" />
      ) : q.isError ? (
        <LoadError what="your projects" error={q.error} onRetry={q.refetch} />
      ) : list.length === 0 ? (
        <p className="empty-note">
          {term ? 'No project matches that.' : 'Projects appear here once your editor sends time.'}
        </p>
      ) : (
        <VirtualList items={list} rowHeight={46} getKey={(p) => p} label="Your projects">
          {(p) => {
            const home = homes.get(p)
            const here = !!selected && home?.id === selected.id
            return (
              <button
                type="button"
                className="project-pick"
                aria-current={here || undefined}
                disabled={!selected || !canEdit || here}
                onClick={() => onPick(p)}
              >
                <span className="ledger-name">{p}</span>
                <span className="small muted flex items-center gap-1.5">
                  {home && <span className="swatch" data-color={home.color} aria-hidden />}
                  {home?.name ?? 'Unfiled'}
                </span>
              </button>
            )
          }}
        </VirtualList>
      )}
    </section>
  )
}
