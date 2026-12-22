import type { ReactNode } from 'react'

/** A row of figures, each with its name above. */
export function Stats({ children, className }: { children: ReactNode; className?: string }) {
  return <dl className={className ? `stats ${className}` : 'stats'}>{children}</dl>
}

export function Stat({
  name,
  note,
  title,
  children,
}: {
  name: string
  note?: ReactNode
  title?: string
  children: ReactNode
}) {
  return (
    <div>
      <dt>{name}</dt>
      <dd className="num" title={title}>
        {children}
        {note && <small>{note}</small>}
      </dd>
    </div>
  )
}
