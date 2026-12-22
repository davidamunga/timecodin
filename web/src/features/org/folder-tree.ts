import type { Folder } from '../../lib/api'

export type Placed = { folder: Folder; depth: number }

/** Lays folders out as a tree: roots first, each followed by its children. */
export function asTree(folders: Folder[]): Placed[] {
  const known = new Set(folders.map((f) => f.id))
  const kids = new Map<number | null, Folder[]>()
  for (const f of folders) {
    const parent = f.parent_id !== null && known.has(f.parent_id) ? f.parent_id : null
    kids.set(parent, [...(kids.get(parent) ?? []), f])
  }
  const walk = (parent: number | null, depth: number): Placed[] =>
    (kids.get(parent) ?? []).flatMap((folder) => [{ folder, depth }, ...walk(folder.id, depth + 1)])
  return walk(null, 0)
}
