import type { ReactNode } from 'react'

/** Things the person has, one a line, each with what can be done to it. */
export function EntryList({ label, children }: { label: string; children: ReactNode }) {
  return (
    <ul className="entries" aria-label={label}>
      {children}
    </ul>
  )
}

export function Entry({ title, detail, children }: { title: ReactNode; detail?: ReactNode; children?: ReactNode }) {
  return (
    <li>
      <span>
        {title}
        {detail && <span className="muted small"> · {detail}</span>}
      </span>
      {children}
    </li>
  )
}
