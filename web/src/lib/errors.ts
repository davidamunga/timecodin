import { ApiError } from './api'

/** What to tell the person when a request fails. The server's own words when
 * it answered; otherwise the request never got there. */
export function errorMessage(err: unknown, offline = 'Could not reach the server'): string {
  return err instanceof ApiError ? err.message : offline
}
