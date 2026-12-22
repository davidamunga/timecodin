import type { ReactNode } from 'react'

/** One setting: what it is on the left, its control on the right. */
export function Setting({ title, about, children }: { title: ReactNode; about?: ReactNode; children?: ReactNode }) {
  return (
    <div className="setting">
      <div>
        <h3>{title}</h3>
        {typeof about === 'string' ? <p>{about}</p> : about}
      </div>
      <div className="setting-control">{children}</div>
    </div>
  )
}
