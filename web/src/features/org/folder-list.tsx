import type { CSSProperties } from 'react'
import { Chip } from '@/components/base/badges/chip'
import { Button } from '@/components/base/buttons/button'
import { CloseButton } from '@/components/base/buttons/close-button'
import type { Folder } from '../../lib/api'
import { asTree } from './folder-tree'

export type FolderActions = {
  onTarget: (id: number | null) => void
  onDelete: (f: Folder) => void
  onRemoveProject: (f: Folder, project: string) => void
}

/** Folders with their projects. Without actions it is only for reading. */
export function FolderList({
  folders,
  target,
  actions,
}: {
  folders: Folder[]
  target: number | null
  actions?: FolderActions
}) {
  return (
    <ul>
      {asTree(folders).map(({ folder: f, depth }) => (
        <li key={f.id} className="folder" data-color={f.color} style={{ '--depth': depth } as CSSProperties}>
          <div className="folder-head">
            <span className="swatch" data-color={f.color} aria-hidden />
            <h3>{f.name}</h3>
            {actions && <FolderButtons folder={f} active={target === f.id} actions={actions} />}
          </div>
          {f.projects.length === 0 ? (
            <p className="muted small mt-1.5!">Empty folder.</p>
          ) : (
            <ul className="chips" aria-label={`Projects in ${f.name}`}>
              {f.projects.map((p) => (
                <li key={p}>
                  <Chip variant="caption" className="gap-1.5">
                    {p}
                    {actions && (
                      <CloseButton
                        size="2xs"
                        className="relative after:absolute after:-inset-2 pointer-coarse:after:-inset-3"
                        aria-label={`Remove ${p} from ${f.name}`}
                        onClick={() => actions.onRemoveProject(f, p)}
                      />
                    )}
                  </Chip>
                </li>
              ))}
            </ul>
          )}
        </li>
      ))}
    </ul>
  )
}

function FolderButtons({ folder: f, active, actions }: { folder: Folder; active: boolean; actions: FolderActions }) {
  return (
    <>
      <Button
        size="small"
        variant={active ? 'primary' : 'secondary'}
        aria-label={`File into ${f.name}`}
        aria-pressed={active}
        onClick={() => actions.onTarget(active ? null : f.id)}
      >
        {active ? 'Filing here' : 'File into'}
      </Button>
      <Button variant="ghost" size="small" aria-label={`Delete ${f.name}`} onClick={() => actions.onDelete(f)}>
        Delete
      </Button>
    </>
  )
}
