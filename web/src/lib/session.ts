import { redirect } from '@tanstack/react-router'
import { ApiError, api, type Me, TZ } from './api'
import { hereQuery, meQuery } from './queries'
import { queryClient } from './query'

let zoneSavedFor = ''

/** Tells the server where this person is, when that is news. Their editor's
 * total, emails and public page then use the same days as they do. */
function saveZone(me: Me) {
  const known = zoneSavedFor === me.username ? TZ : me.timezone
  // Browsers that hide where they are say UTC: no reason to forget the zone.
  if (me.demo || !TZ || TZ === known || (TZ === 'UTC' && known)) return
  zoneSavedFor = me.username
  api.setTimezone(TZ).catch(() => {}) // the next visit tries again
}

/** The signed-in user, or null for a visitor. */
export async function whoIsHere() {
  if (queryClient.getQueryData(meQuery.queryKey)) return requireUser()
  return (await queryClient.fetchQuery(hereQuery)) ? requireUser() : null
}

/** Resolve the signed-in user or send them to the login page. */
export async function requireUser(next?: string) {
  try {
    const me = await queryClient.ensureQueryData(meQuery)
    saveZone(me)
    return me
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) throw redirect({ to: '/login', search: next ? { next } : {} })
    throw err
  }
}
