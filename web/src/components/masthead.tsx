import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'

export type Crumb = { label: string; to?: string; params?: Record<string, string> }

/** Title block of every page: breadcrumbs (org › section › item), title,
 * an optional intro line, and actions on the right. */
export function Masthead({
  crumbs,
  title,
  children,
  actions,
}: {
  crumbs: Crumb[]
  title: ReactNode
  children?: ReactNode
  actions?: ReactNode
}) {
  return (
    <header className="masthead">
      <nav aria-label="Breadcrumb" className="crumbs eyebrow">
        {crumbs.map((c, i) => (
          <span key={`${c.to} ${c.label}`} className="contents">
            {i > 0 && <span aria-hidden>/</span>}
            {c.to ? (
              <Link to={c.to} params={c.params as never}>
                {c.label}
              </Link>
            ) : (
              <span aria-current="page">{c.label}</span>
            )}
          </span>
        ))}
      </nav>
      <div className="masthead-top">
        <h1>{title}</h1>
        {actions && <div className="row-actions">{actions}</div>}
      </div>
      {children && <p>{children}</p>}
    </header>
  )
}

export function SectionHead({ no, title, aside }: { no?: ReactNode; title: string; aside?: ReactNode }) {
  return (
    <div className="section-head">
      <h2>
        {no && (
          <span className="no" aria-hidden>
            {no}
          </span>
        )}
        {title}
      </h2>
      {aside}
    </div>
  )
}
