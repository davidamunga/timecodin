import { redirect } from '@tanstack/react-router'
import { ApiError } from './api'
import { meQuery } from './queries'
import { queryClient } from './query'

/** Resolve the signed-in user or send them to the login page. */
export async function requireUser(next?: string) {
  try {
    return await queryClient.ensureQueryData(meQuery)
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) throw redirect({ to: '/login', search: next ? { next } : {} })
    throw err
  }
}
