import { redirect } from '@tanstack/react-router'
import { api, ApiError } from './api'
import { queryClient } from './query'

export const meQuery = { queryKey: ['me'], queryFn: api.me, staleTime: 5 * 60_000 }
export const orgsQuery = { queryKey: ['orgs'], queryFn: api.orgs }

/** Resolve the signed-in user or send them to the login page. */
export async function requireUser() {
  try {
    return await queryClient.ensureQueryData(meQuery)
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) throw redirect({ to: '/login' })
    throw err
  }
}
