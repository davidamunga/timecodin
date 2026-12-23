import { useLiveQuery } from '@tanstack/react-db'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useId, useState } from 'react'
import { RowsSkeleton } from '../components/loading'
import { Masthead } from '../components/masthead'
import { FormError, LoadError } from '../components/ui/feedback'
import { type FolderActions, FolderList } from '../features/org/folder-list'
import { type FolderDraft, NewFolder } from '../features/org/new-folder'
import { ProjectPicker } from '../features/org/project-picker'
import { useOptimistic } from '../hooks/use-optimistic'
import { useOrg } from '../hooks/use-org'
import { ask } from '../lib/ask'
import { foldersCollection } from '../lib/collections'
import { foldersQuery } from '../lib/queries'

export const Route = createFileRoute('/o/$org/folders')({ component: Folders })

function Folders() {
  const org = useOrg()
  const canEdit = org.role !== 'member'
  const folders = foldersCollection(org.slug)
  // The collection fetches; this only watches the same query for a failure.
  const { error: failed } = useQuery({ ...foldersQuery(org.slug), enabled: false })
  const { data = [], isLoading } = useLiveQuery({
    query: (q) => q.from({ f: folders }).orderBy(({ f }) => f.name, 'asc'),
  })
  const { track, error } = useOptimistic()
  const titleId = useId()
  const [target, setTarget] = useState<number | null>(null)
  const selected = data.find((f) => f.id === target) ?? null

  const create = (draft: FolderDraft) => {
    // The server's id replaces this one on refetch.
    void track(folders.insert({ ...draft, id: -Date.now(), projects: [] }))
    setTarget(null)
  }
  const file = (project: string) => {
    if (!selected || selected.projects.includes(project)) return
    void track(
      folders.update(selected.id, (d) => {
        d.projects = [...d.projects, project].sort()
      }),
    )
  }
  const actions: FolderActions = {
    onTarget: setTarget,
    onDelete: async (f) => {
      const sure = await ask({
        title: `Delete the folder “${f.name}”?`,
        about: 'Its projects stay; they just become unfiled.',
        yes: 'Delete folder',
        danger: true,
      })
      if (sure) void track(folders.delete(f.id))
    },
    onRemoveProject: (f, project) =>
      void track(
        folders.update(f.id, (d) => {
          d.projects = d.projects.filter((p) => p !== project)
        }),
      ),
  }

  return (
    <div className="page">
      <Masthead
        crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Folders' }]}
        title="Folders"
      >
        Group projects into folders, such as a client or a product. Each project lives in one folder.
      </Masthead>

      <div className="split">
        <section aria-labelledby={titleId}>
          <h2 id={titleId} className="pane-title">
            <span>Folders</span>
            <span>{data.length}</span>
          </h2>
          {canEdit && <NewFolder parents={isLoading ? undefined : data} onCreate={create} />}
          <FormError>{error}</FormError>
          {failed && data.length === 0 ? (
            <LoadError what="the folders" error={failed} onRetry={() => folders.utils.refetch()} />
          ) : isLoading ? (
            <RowsSkeleton rows={8} label="Loading folders" />
          ) : data.length === 0 ? (
            <p className="empty-note">
              No folders yet.{' '}
              {canEdit ? 'Name one above, then file projects into it from the list.' : 'An admin can create them.'}
            </p>
          ) : (
            <FolderList folders={data} target={target} actions={canEdit ? actions : undefined} />
          )}
        </section>
        <ProjectPicker folders={data} selected={selected} onPick={file} canEdit={canEdit} />
      </div>
    </div>
  )
}
