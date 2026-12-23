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
    // Scrolls sideways when it is too wide. On touch it has room above and
    // below, for a taller area to tap than the buttons show.
    <div className="segmented max-w-full overflow-x-auto [scrollbar-width:none] pointer-coarse:-my-2 pointer-coarse:py-2">
      <SegmentedControl
        aria-label={label}
        className="min-w-max [&_[role=radio]]:grow"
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
            className="pointer-coarse:after:absolute pointer-coarse:after:inset-x-0 pointer-coarse:after:-inset-y-2"
            // React Aria drops this one as a prop.
            ref={(el: HTMLButtonElement | null) => {
              if (o.shortcut) el?.setAttribute('aria-keyshortcuts', o.shortcut)
            }}
          >
            <span>{o.label}</span>
          </SegmentedControlItem>
        ))}
      </SegmentedControl>
    </div>
  )
}
