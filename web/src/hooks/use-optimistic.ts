import { useState } from 'react'
import { errorMessage } from '../lib/errors'

type Saving = { when: (state: 'settled') => Promise<unknown> }

/** Changes to a collection show at once and are undone if the server says no.
 * This keeps the reason, so the undo isn't a mystery. */
export function useOptimistic() {
  const [error, setError] = useState<string | null>(null)
  const track = (change: Saving) => {
    setError(null)
    return change.when('settled').then(
      () => true,
      (err: unknown) => {
        setError(errorMessage(err))
        return false
      },
    )
  }
  return { track, error }
}
