import { useVirtualizer } from '@tanstack/react-virtual'
import { type ReactNode, useRef } from 'react'

/** A list that may be long: scrolls in its own box and draws only the rows in
 * sight. Every row is the same height. */
export function VirtualList<T>({
  items,
  rowHeight,
  getKey,
  label,
  children,
}: {
  items: T[]
  rowHeight: number
  getKey: (item: T) => string
  label: string
  children: (item: T) => ReactNode
}) {
  const scroller = useRef<HTMLDivElement>(null)
  const v = useVirtualizer({
    count: items.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => rowHeight,
    overscan: 10,
  })
  return (
    <div ref={scroller} className="ledger-scroll virtual">
      <ul aria-label={label} style={{ height: v.getTotalSize() }}>
        {v.getVirtualItems().map((row) => {
          const item = items[row.index]
          return (
            <li
              key={getKey(item)}
              aria-setsize={items.length}
              aria-posinset={row.index + 1}
              style={{ height: rowHeight, transform: `translateY(${row.start}px)` }}
            >
              {children(item)}
            </li>
          )
        })}
      </ul>
    </div>
  )
}
