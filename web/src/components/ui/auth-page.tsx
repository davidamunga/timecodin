import { type ReactNode, useId } from 'react'
import { Wordmark } from '../logo'

/** The one-column page used before signing in and for links from email. */
export function AuthPage({
  title,
  intro,
  wide,
  children,
  after,
}: {
  title?: ReactNode
  intro?: ReactNode
  wide?: boolean
  children?: ReactNode
  after?: ReactNode
}) {
  const titleId = useId()
  return (
    <main className="auth">
      <section className={wide ? 'auth-form wide' : 'auth-form'} aria-labelledby={title ? titleId : undefined}>
        <span className="wordmark" role="img" aria-label="TimeCodin">
          <Wordmark />
        </span>
        {title && (
          <div className="auth-head">
            <h1 id={titleId}>{title}</h1>
            {intro}
          </div>
        )}
        {children}
      </section>
      {after}
    </main>
  )
}
