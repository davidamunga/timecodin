import type { ReactNode } from 'react'
import { Button } from '@/components/base/buttons/button'
import { errorMessage } from '../../lib/errors'

/** Why something didn't work. Announced when it appears; renders nothing
 * while there is nothing to say. */
export function FormError({ children, center }: { children?: ReactNode; center?: boolean }) {
  if (!children) return null
  return (
    <p role="alert" className={center ? 'field-error text-center' : 'field-error'}>
      {children}
    </p>
  )
}

/** That something did work. */
export function FormNote({ children }: { children?: ReactNode }) {
  if (!children) return null
  return (
    <p role="status" className="muted small">
      {children}
    </p>
  )
}

/** In place of content that couldn't be loaded, with a way to try again. */
export function LoadError({ what, error, onRetry }: { what: string; error: unknown; onRetry: () => unknown }) {
  return (
    <div role="alert" className="load-error">
      <p className="field-error">
        Couldn’t load {what}. {errorMessage(error)}
      </p>
      <Button variant="secondary" size="small" onClick={() => onRetry()}>
        Try again
      </Button>
    </div>
  )
}
