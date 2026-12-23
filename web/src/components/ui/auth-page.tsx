import { type ReactNode, useId } from 'react'
import { Wordmark } from '../logo'

const focus = (el: HTMLElement | null) => el?.focus()

/** The one-column page used before signing in and for links from email. */
export function AuthPage({
  title,
  intro,
  wide,
  children,
  after,
  above,
  focusTitle,
}: {
  title?: ReactNode
  intro?: ReactNode
  wide?: boolean
  children?: ReactNode
  after?: ReactNode
  /** Between the logo and the title. */
  above?: ReactNode
  /** Moves the keyboard and screen readers to the title when it appears. */
  focusTitle?: boolean
}) {
  const titleId = useId()
  return (
    <main className="auth">
      <section className={wide ? 'auth-form wide' : 'auth-form'} aria-labelledby={title ? titleId : undefined}>
        <span className="wordmark" role="img" aria-label="TimeCodin">
          <Wordmark />
        </span>
        {above}
        {title && (
          <div className="auth-head">
            <h1 id={titleId} {...(focusTitle && { tabIndex: -1, ref: focus })}>
              {title}
            </h1>
            {intro}
          </div>
        )}
        {children}
      </section>
      {after}
    </main>
  )
}
