import type { ReactNode } from 'react'

/** A name after its flag or logo. When a long one needs a second line, the
 * icon stays with the start of the name instead of ending the line alone. */
export function WithIcon({ icon, name }: { icon: ReactNode; name: string }) {
  const [start = ''] = /^[^\s-]{1,12}/.exec(name) ?? []
  return (
    <>
      <span className="whitespace-nowrap">
        {icon}
        {start}
      </span>
      {name.slice(start.length)}
    </>
  )
}
