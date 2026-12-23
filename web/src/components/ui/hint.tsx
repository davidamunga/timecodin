import { type ReactNode, useId, useRef, useState } from 'react'
import { Button, Popover } from 'react-aria-components'
import { cx } from '@/utils/cx'

/** Words that explain themselves: point at them, tap them or press Enter.
 * Screen readers get the explanation with the words. */
export function Hint({ text, className, children }: { text: string; className?: string; children: ReactNode }) {
  const [open, setOpen] = useState(false)
  const trigger = useRef<HTMLButtonElement>(null)
  const id = useId()
  return (
    <>
      <Button
        ref={trigger}
        aria-describedby={id}
        className={cx(
          'relative cursor-help rounded-xs text-inherit outline-none after:absolute after:-inset-1 pointer-coarse:after:-inset-3',
          'underline decoration-dotted decoration-text-tertiary underline-offset-4',
          'focus-visible:ring-2 focus-visible:ring-border-focus-ring',
          className,
        )}
        onHoverChange={setOpen}
        // A mouse has it open already, so a click must not close it.
        onPress={(e) => setOpen((was) => e.pointerType === 'mouse' || !was)}
        onBlur={() => setOpen(false)}
        onKeyDown={(e) => e.key === 'Escape' && setOpen(false)}
      >
        {children}
      </Button>
      <span id={id} hidden>
        {text}
      </span>
      <Popover
        triggerRef={trigger}
        isOpen={open}
        onOpenChange={setOpen}
        isNonModal
        placement="top"
        offset={8}
        className={cx(
          'z-110 max-w-[16rem] rounded-lg border border-border-button-default bg-background-primary-default px-3 py-2 text-start text-body-regular text-text-primary shadow-dropdown',
          'transition-opacity duration-150 ease-out data-[entering]:opacity-0 data-[exiting]:opacity-0',
        )}
      >
        <span aria-hidden>{text}</span>
      </Popover>
    </>
  )
}
