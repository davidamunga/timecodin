import { useRouterState } from '@tanstack/react-router'
import { useState } from 'react'
import { Button } from '@/components/base/buttons/button'
import { RouterButton } from '@/components/ui/router-button'

const KEY = 'timecodin:update-later'

function later() {
  try {
    return localStorage.getItem(KEY)
  } catch {
    return null
  }
}

/** Tells the server's admin, on any page, that a newer version is out. "Later"
 * hides it in this browser until the version after. */
export function UpdateBanner({ org, tag }: { org: string; tag: string }) {
  const [hidden, setHidden] = useState(later)
  const here = useRouterState({ select: (s) => s.location.pathname.endsWith('/admin') })
  if (hidden === tag || here) return null
  return (
    <section className="join-requests" aria-label="New version">
      <div className="join-request">
        <p>
          <b>TimeCodin {tag}</b> is out.
        </p>
        <span className="row-actions">
          <RouterButton to="/o/$org/admin" params={{ org }} size="small">
            See what’s new
          </RouterButton>
          <Button
            variant="secondary"
            size="small"
            onClick={() => {
              try {
                localStorage.setItem(KEY, tag)
              } catch {
                // Private windows may refuse; it is hidden for now all the same.
              }
              setHidden(tag)
            }}
          >
            Later
          </Button>
        </span>
      </div>
    </section>
  )
}
