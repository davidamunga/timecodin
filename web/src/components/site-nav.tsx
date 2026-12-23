import { Link } from '@tanstack/react-router'
import { GitHubLink } from './github'
import { SkipLink } from './skip-link'

/** The corner of pages that people can open without signing in. */
export const SiteNav = () => (
  <>
    <SkipLink />
    <nav className="site-nav" aria-label="TimeCodin">
      <Link to="/about">About</Link>
      <Link to="/help">Help</Link>
      <GitHubLink />
    </nav>
  </>
)
