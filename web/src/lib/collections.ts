// TanStack DB collections for the entities users edit interactively: folders
// and teams. Writes apply optimistically in the UI, are sent to the API, and
// the server's confirmed state replaces them when the request settles (or the
// optimistic change is rolled back if it fails).

import { queryCollectionOptions } from '@tanstack/query-db-collection'
import { createCollection } from '@tanstack/react-db'
import { api, type Folder, type Team } from './api'
import { foldersQuery, teamsQuery } from './queries'
import { queryClient } from './query'

const folderCache = new Map<string, ReturnType<typeof makeFolders>>()
const teamCache = new Map<string, ReturnType<typeof makeTeams>>()

function makeFolders(slug: string) {
  return createCollection(
    queryCollectionOptions<Folder>({
      id: `folders:${slug}`,
      queryKey: foldersQuery(slug).queryKey,
      queryClient,
      queryFn: () => api.folders(slug),
      getKey: (f) => f.id,
      onInsert: async ({ transaction, collection }) => {
        for (const m of transaction.mutations) {
          await api.createFolder(slug, {
            name: m.modified.name,
            color: m.modified.color,
            parent_id: m.modified.parent_id,
          })
        }
        await collection.utils.refetch()
      },
      onUpdate: async ({ transaction, collection }) => {
        for (const m of transaction.mutations) {
          const { name, color, projects } = m.changes
          if (name !== undefined || color !== undefined) await api.updateFolder(slug, m.original.id, { name, color })
          if (projects !== undefined) await api.setFolderProjects(slug, m.original.id, projects)
        }
        // A project lives in one folder, so moving it changes another folder too.
        await collection.utils.refetch()
      },
      onDelete: async ({ transaction, collection }) => {
        for (const m of transaction.mutations) await api.deleteFolder(slug, m.original.id)
        await collection.utils.refetch()
      },
    }),
  )
}

function makeTeams(slug: string) {
  return createCollection(
    queryCollectionOptions<Team>({
      id: `teams:${slug}`,
      queryKey: teamsQuery(slug).queryKey,
      queryClient,
      queryFn: () => api.teams(slug),
      getKey: (t) => t.slug,
      onInsert: async ({ transaction, collection }) => {
        for (const m of transaction.mutations) {
          await api.createTeam(slug, { name: m.modified.name, description: m.modified.description })
        }
        await collection.utils.refetch()
      },
      onUpdate: async ({ transaction, collection }) => {
        for (const m of transaction.mutations) {
          const { name, description, visibility } = m.changes
          await api.updateTeam(slug, m.original.slug, { name, description, visibility })
        }
        await collection.utils.refetch()
      },
      onDelete: async ({ transaction, collection }) => {
        for (const m of transaction.mutations) await api.deleteTeam(slug, m.original.slug)
        await collection.utils.refetch()
      },
    }),
  )
}

export function foldersCollection(slug: string) {
  let c = folderCache.get(slug)
  if (!c) {
    c = makeFolders(slug)
    folderCache.set(slug, c)
  }
  return c
}

export function teamsCollection(slug: string) {
  let c = teamCache.get(slug)
  if (!c) {
    c = makeTeams(slug)
    teamCache.set(slug, c)
  }
  return c
}

/** Forget cached collections for an org (after it is deleted or left). */
export function dropOrgCollections(slug: string) {
  folderCache.delete(slug)
  teamCache.delete(slug)
}
