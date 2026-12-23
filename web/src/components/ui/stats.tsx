import type { ReactNode } from 'react'
import { Hint } from './hint'

/** A row of figures, each with its name above. */
export function Stats({ children, className }: { children: ReactNode; className?: string }) {
  return <dl className={className ? `stats ${className}` : 'stats'}>{children}</dl>
}

export function Stat({
  name,
  note,
  hint,
  title,
  children,
}: {
  name: string
  note?: ReactNode
  /** Explains the name. */
  hint?: string
  title?: string
  children: ReactNode
}) {
  return (
    <div>
      <dt>{hint ? <Hint text={hint}>{name}</Hint> : name}</dt>
      <dd className="num" title={title}>
        {children}
        {note && <small>{note}</small>}
      </dd>
    </div>
  )
}
