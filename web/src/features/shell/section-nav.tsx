import { Link, useLocation } from '@tanstack/react-router'
import { useLayoutEffect, useRef } from 'react'
import type { OrgListItem } from '../../lib/api'
import { sectionsFor } from './sections'

let hadFocus = false

/** The sections of an organization. On a phone they scroll sideways, and the
 * current one is brought into view. */
export function SectionNav({ org }: { org: OrgListItem }) {
  const nav = useRef<HTMLElement>(null)
  const path = useLocation({ select: (l) => l.pathname })
  // biome-ignore lint/correctness/useExhaustiveDependencies: the current link changes with the path
  useLayoutEffect(() => {
    const el = nav.current
    const link = el?.querySelector<HTMLElement>('[aria-current="page"]')
    if (el && link) el.scrollLeft = link.offsetLeft - (el.clientWidth - link.offsetWidth) / 2
  }, [path])
  // Some pages bring a new copy of the bar: the link that was used keeps the focus.
  useLayoutEffect(() => {
    const el = nav.current
    if (hadFocus) el?.querySelector<HTMLElement>('[aria-current="page"]')?.focus({ preventScroll: true })
    hadFocus = false
    return () => {
      hadFocus = !!el?.contains(document.activeElement)
    }
  }, [])
  return (
    <nav className="nav" aria-label="Sections" ref={nav}>
      {sectionsFor(org).map((s) => (
        // The router sets aria-current="page" itself; overview must match exactly.
        <Link
          key={s.key}
          to={s.to}
          params={{ org: org.slug }}
          search={s.search}
          activeOptions={{ exact: s.key === 'overview', includeSearch: false }}
        >
          {s.label}
        </Link>
      ))}
    </nav>
  )
}
