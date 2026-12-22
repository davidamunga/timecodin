import type { ReactNode } from 'react'
import { SegmentedControl, SegmentedControlItem } from '@/components/base/segmented-control/segmented-control'

export type Segment<T extends string> = { value: T; label: ReactNode; shortcut?: string }

/** Pick one of a few. Pressing the one already picked keeps it. */
export function Segmented<T extends string>({
  label,
  value,
  onChange,
  options,
  disabled,
}: {
  label: string
  value: T
  onChange: (value: T) => void
  options: readonly Segment<T>[]
  disabled?: boolean
}) {
  return (
    <SegmentedControl
      aria-label={label}
      className="max-w-full overflow-x-auto [&_[role=radio]]:grow [scrollbar-width:none]"
      selectedKeys={[value]}
      isDisabled={disabled}
      onSelectionChange={(keys) => {
        const [picked] = keys
        if (picked !== undefined) onChange(picked as T)
      }}
    >
      {options.map((o) => (
        <SegmentedControlItem
          key={o.value}
          id={o.value}
          // React Aria drops this one as a prop.
          ref={(el: HTMLButtonElement | null) => {
            if (o.shortcut) el?.setAttribute('aria-keyshortcuts', o.shortcut)
          }}
        >
          <span>{o.label}</span>
        </SegmentedControlItem>
      ))}
    </SegmentedControl>
  )
}
