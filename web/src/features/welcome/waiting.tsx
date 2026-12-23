import type { ReactNode } from 'react'

/** Says what the page is waiting for, with a dot that breathes meanwhile
 * and turns steady once it is done. */
export const Waiting = ({ done, children }: { done?: boolean; children: ReactNode }) => (
  <p className="wizard-waiting" role="status" data-done={done || undefined}>
    <i aria-hidden />
    {children}
  </p>
)
