import { Link } from '@tanstack/react-router'
import { useVisitor } from '../hooks/use-visitor'
import { GitHubLink } from './github'
import { SkipLink } from './skip-link'
import { RouterButton } from './ui/router-button'

/** The corner of pages that people can open without signing in. `join` is off
 * where the page itself is the way in. */
export const SiteNav = ({ join = true }: { join?: boolean }) => (
  <>
    <SkipLink />
    <nav className="site-nav" aria-label="TimeCodin">
      <Link to="/about">About</Link>
      <Link to="/help">Help</Link>
      <GitHubLink />
      {join && <WayIn />}
    </nav>
  </>
)

function WayIn() {
  const visitor = useVisitor()
  if (visitor === 'member') return null
  if (visitor === 'closed') return <Link to="/login">Sign in</Link>
  return (
    <span className={visitor === 'unknown' ? 'await' : undefined}>
      <RouterButton to="/login" search={{ signup: true }} size="small">
        Sign up
      </RouterButton>
    </span>
  )
}
