import type { ReactNode } from 'react'

/** Says what the page is waiting for, with a dot that breathes meanwhile. */
export const Waiting = ({ children }: { children: ReactNode }) => (
  <p className="wizard-waiting" role="status">
    <i aria-hidden />
    {children}
  </p>
)
