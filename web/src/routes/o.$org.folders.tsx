import { useMemo, useRef, useState } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { useLiveQuery } from '@tanstack/react-db'
import { useForm } from '@tanstack/react-form'
import { useDebouncedValue } from '@tanstack/react-pacer'
import { useVirtualizer } from '@tanstack/react-virtual'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Masthead } from '../components/Masthead'
import { api, FOLDER_COLORS, type Folder, type FolderColor } from '../lib/api'
import { foldersCollection } from '../lib/collections'
import { useOrg } from './o.$org'
import { RowsSkeleton } from '../components/Loading'

export const Route = createFileRoute('/o/$org/folders')({ component: Folders })

function Folders() {
  const org = useOrg()
  const canEdit = org.role !== 'member'
  const folders = foldersCollection(org.slug)
  const { data = [], isLoading } = useLiveQuery({
    query: (q) => q.from({ f: folders }).orderBy(({ f }) => f.name, 'asc'),
  })
  const [target, setTarget] = useState<number | null>(null)
  const selected = data.find((f) => f.id === target) ?? null

  // Lay folders out as a tree: roots first, each followed by its children.
  const tree = useMemo(() => {
    const kids = new Map<number | null, Folder[]>()
    for (const f of data) {
      const p = data.some((x) => x.id === f.parent_id) ? f.parent_id : null
      kids.set(p, [...(kids.get(p) ?? []), f])
    }
    const out: { f: Folder; depth: number }[] = []
    const walk = (p: number | null, depth: number) => {
      for (const f of kids.get(p) ?? []) {
        out.push({ f, depth })
        walk(f.id, depth + 1)
      }
    }
    walk(null, 0)
    return out
  }, [data])

  function removeProject(f: Folder, name: string) {
    folders.update(f.id, (d) => {
      d.projects = d.projects.filter((p) => p !== name)
    })
  }

  function addProject(name: string) {
    if (!selected || selected.projects.includes(name)) return
    folders.update(selected.id, (d) => {
      d.projects = [...d.projects, name].sort()
    })
  }

  return (
    <div className="page">
      <Masthead crumbs={[{ label: org.name, to: '/o/$org', params: { org: org.slug } }, { label: 'Folders' }]} title="Folders">
        Group projects into folders, such as a client or a product. Each project lives in one folder.
      </Masthead>

      <div className="split">
        <section aria-labelledby="folders-title">
          <h2 id="folders-title" className="pane-title">
            <span>Folders</span>
            <span>{data.length}</span>
          </h2>
          {canEdit && <NewFolder slug={org.slug} parents={data} onCreated={() => setTarget(null)} />}
          {isLoading ? (
            <RowsSkeleton rows={4} label="Loading folders" />
          ) : tree.length === 0 ? (
            <p className="empty-note">
              No folders yet. {canEdit ? 'Name one above, then file projects into it from the list.' : 'An admin can create them.'}
            </p>
          ) : (
            <ul>
              {tree.map(({ f, depth }) => (
                <li key={f.id} className="folder" data-color={f.color} style={{ marginLeft: `${depth * 1.4}rem` }}>
                  <div className="folder-head">
                    <span className="swatch" data-color={f.color} aria-hidden />
                    <h3>{f.name}</h3>
                    {canEdit && (
                      <>
                        <button
                          type="button"
                          className={target === f.id ? 'btn btn-primary btn-sm' : 'btn btn-sm'}
                          aria-pressed={target === f.id}
                          onClick={() => setTarget(target === f.id ? null : f.id)}
                        >
                          {target === f.id ? 'Filing here' : 'File into'}
                        </button>
                        <button
                          type="button"
                          className="btn btn-quiet btn-sm"
                          onClick={() => {
                            if (confirm(`Delete the folder “${f.name}”? Its projects stay; they just become unfiled.`)) folders.delete(f.id)
                          }}
                        >
                          Delete
                        </button>
                      </>
                    )}
                  </div>
                  {f.projects.length === 0 ? (
                    <p className="muted small" style={{ marginTop: '0.4rem' }}>
                      Empty folder.
                    </p>
                  ) : (
                    <ul className="chips" aria-label={`Projects in ${f.name}`}>
                      {f.projects.map((p) => (
                        <li key={p} className="chip">
                          {p}
                          {canEdit && (
                            <button type="button" aria-label={`Remove ${p} from ${f.name}`} onClick={() => removeProject(f, p)}>
                              ×
                            </button>
                          )}
                        </li>
                      ))}
                    </ul>
                  )}
                </li>
              ))}
            </ul>
          )}
        </section>

        <ProjectPicker folders={data} selected={selected} onPick={addProject} canEdit={canEdit} />
      </div>
    </div>
  )
}

function NewFolder({ slug, parents, onCreated }: { slug: string; parents: Folder[]; onCreated: () => void }) {
  const folders = foldersCollection(slug)
  const form = useForm({
    defaultValues: { name: '', color: 'vermilion' as FolderColor, parent: '' },
    onSubmit: ({ value, formApi }) => {
      folders.insert({
        id: -Date.now(), // replaced by the server's id on refetch
        name: value.name.trim(),
        color: value.color,
        parent_id: value.parent ? Number(value.parent) : null,
        projects: [],
      })
      formApi.reset()
      onCreated()
    },
  })

  return (
    <form
      className="inline-form"
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <form.Field
        name="name"
        validators={{
          onChange: ({ value }) => (value.trim().length > 60 ? 'Keep it under 60 characters' : undefined),
          onSubmit: ({ value }) => (!value.trim() ? 'Give the folder a name' : undefined),
        }}
      >
        {(field) => (
          <Field invalid={field.state.meta.errors.length > 0 || undefined}>
            <FieldLabel>New folder</FieldLabel>
            <Input
              placeholder="Client work"
              value={field.state.value}
              onBlur={field.handleBlur}
              onChange={(e) => field.handleChange(e.currentTarget.value)}
            />
            {field.state.meta.errors[0] && <span className="field-error">{field.state.meta.errors[0]}</span>}
          </Field>
        )}
      </form.Field>
      {parents.length > 0 && (
        <form.Field name="parent">
          {(field) => (
            <label style={{ display: 'grid', gap: '0.4rem' }}>
              <span className="label">Inside</span>
              <select className="select" value={field.state.value} onChange={(e) => field.handleChange(e.currentTarget.value)}>
                <option value="">Top level</option>
                {parents.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </label>
          )}
        </form.Field>
      )}
      <form.Field name="color">
        {(field) => (
          <fieldset className="swatches" style={{ border: 0, padding: 0, margin: 0 }}>
            <legend className="sr-only">Colour</legend>
            {FOLDER_COLORS.map((c) => (
              <label key={c} title={c}>
                <input type="radio" name="color" value={c} checked={field.state.value === c} onChange={() => field.handleChange(c)} />
                <span className="swatch" data-color={c} style={{ width: '1rem', height: '1rem' }} />
                <span className="sr-only">{c}</span>
              </label>
            ))}
          </fieldset>
        )}
      </form.Field>
      <form.Subscribe selector={(s) => s.canSubmit}>
        {(ok) => (
          <button type="submit" className="btn btn-primary" disabled={!ok}>
            Add folder
          </button>
        )}
      </form.Subscribe>
    </form>
  )
}

const ROW = 46

function ProjectPicker({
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
  const projects = useQuery({ queryKey: ['projects'], queryFn: api.projects })
  const [search, setSearch] = useState('')
  // Filtering is cheap, but a long list re-rendering on every keystroke is not.
  const [term] = useDebouncedValue(search, { wait: 150 })
  const where = useMemo(() => {
    const m = new Map<string, Folder>()
    for (const f of folders) for (const p of f.projects) m.set(p, f)
    return m
  }, [folders])
  const list = useMemo(() => {
    const t = term.trim().toLowerCase()
    return (projects.data ?? []).filter((p) => !t || p.toLowerCase().includes(t))
  }, [projects.data, term])

  const scroller = useRef<HTMLDivElement>(null)
  const v = useVirtualizer({ count: list.length, getScrollElement: () => scroller.current, estimateSize: () => ROW, overscan: 10 })

  return (
    <section aria-labelledby="projects-title">
      <h2 id="projects-title" className="pane-title">
        <span>Your projects</span>
        <span>
          {list.length}
          {term && ` of ${projects.data?.length ?? 0}`}
        </span>
      </h2>
      <p className="small muted" style={{ marginBottom: '0.8rem' }} aria-live="polite">
        {!canEdit
          ? 'Only admins can file projects.'
          : selected
            ? `Click a project to file it into “${selected.name}”.`
            : 'Choose “File into” on a folder, then click projects here.'}
      </p>
      <Input type="search" aria-label="Filter projects" placeholder="Filter projects…" value={search} onChange={(e) => setSearch(e.currentTarget.value)} />
      {projects.isLoading ? (
        <RowsSkeleton rows={5} label="Loading projects" />
      ) : list.length === 0 ? (
        <p className="empty-note">{term ? 'No project matches that.' : 'Projects appear here once your editor sends time.'}</p>
      ) : (
        <div ref={scroller} className="ledger-scroll" style={{ marginTop: '0.6rem', maxHeight: '32rem' }}>
          <ul style={{ height: v.getTotalSize(), position: 'relative' }}>
            {v.getVirtualItems().map((row) => {
              const p = list[row.index]
              const home = where.get(p)
              const here = !!selected && home?.id === selected.id
              return (
                <li
                  key={p}
                  style={{ position: 'absolute', top: 0, left: 0, right: 0, height: ROW, transform: `translateY(${row.start}px)` }}
                >
                  <button
                    type="button"
                    className="row pick"
                    style={{ all: 'unset', boxSizing: 'border-box', display: 'grid', gridTemplateColumns: 'minmax(0,1fr) auto', gap: '1rem', alignItems: 'center', width: '100%', height: ROW, padding: '0 0.3rem', borderBottom: '1px solid var(--rule)', cursor: selected && canEdit ? 'pointer' : 'default' }}
                    aria-current={here || undefined}
                    disabled={!selected || !canEdit || here}
                    onClick={() => onPick(p)}
                  >
                    <span className="ledger-name">{p}</span>
                    <span className="small muted" style={{ display: 'flex', gap: '0.4rem', alignItems: 'center' }}>
                      {home ? (
                        <>
                          <span className="swatch" data-color={home.color} aria-hidden />
                          {home.name}
                        </>
                      ) : (
                        'Unfiled'
                      )}
                    </span>
                  </button>
                </li>
              )
            })}
          </ul>
        </div>
      )}
    </section>
  )
}
