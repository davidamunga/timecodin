import { useVisitor } from '../hooks/use-visitor'
import { cx } from '../utils/cx'
import { RouterButton } from './ui/router-button'

type Props = { title: string; about?: string; action?: string }

/** Asks a visitor to make an account. Members don't see it, and neither does
 * anyone on a server with sign-up closed. Its place is kept until we know. */
export function StartFree({ title, about, action = 'Start tracking free' }: Props) {
  const visitor = useVisitor()
  if (visitor === 'member' || visitor === 'closed') return null
  return (
    <section className={cx('board-invite start-free', visitor === 'unknown' && 'await')} aria-label={title}>
      <h2>{title}</h2>
      {about && <p>{about}</p>}
      <div className="invite-actions">
        <RouterButton to="/login" search={{ signup: true }}>
          {action}
        </RouterButton>
        <RouterButton to="/login" variant="ghost">
          I have an account
        </RouterButton>
      </div>
    </section>
  )
}
