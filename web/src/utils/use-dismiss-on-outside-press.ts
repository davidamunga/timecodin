'use client'

import type { RefObject } from 'react'
import { useEffect, useRef } from 'react'

/**
 * React Aria's `Popover` couples "non-modal" with "not dismissable on
 * outside interaction" — `isNonModal` (which we set to avoid the scroll
 * lock / focus trap that comes with a modal popover) also silently disables
 * its built-in outside-click-to-close behavior. This restores just that
 * piece manually: closes when a pointerdown lands outside every given ref
 * (typically the trigger + the popover's own content).
 */
export function useDismissOnOutsidePress(
  isOpen: boolean,
  onDismiss: () => void,
  refs: RefObject<HTMLElement | null>[],
) {
  useEffect(() => {
    if (!isOpen) return

    const handlePointerDown = (event: PointerEvent) => {
      const target = event.target as Node
      if (refs.some((ref) => ref.current?.contains(target))) return
      onDismiss()
    }

    document.addEventListener('pointerdown', handlePointerDown, true)
    return () => document.removeEventListener('pointerdown', handlePointerDown, true)
  }, [isOpen, onDismiss, refs])
}

/**
 * Companion fix for the same `isNonModal` popovers: pressing the trigger
 * while the popover is open should close it (toggle), but React Aria fires
 * `onOpenChange(false)` immediately followed by `onOpenChange(true)` within
 * the same press, so the popover never actually closes.
 *
 * Each press on the trigger decides for itself: one that starts while open
 * may only close, one that starts while closed may open. Nothing is carried
 * over to the next press, so quick presses all count. Wire the returned guard
 * into the component's `onOpenChange`:
 *
 *   const allowOpenChange = useTriggerToggle(isOpen, triggerRef);
 *   <AriaSelect onOpenChange={(o) => allowOpenChange(o) && setIsOpen(o)} …
 */
export function useTriggerToggle(isOpen: boolean, triggerRef: RefObject<HTMLElement | null>) {
  const isOpenRef = useRef(isOpen)
  const closingPressRef = useRef(false)

  useEffect(() => {
    isOpenRef.current = isOpen
  }, [isOpen])

  useEffect(() => {
    const onPointerDown = (event: PointerEvent) => {
      closingPressRef.current = isOpenRef.current && !!triggerRef.current?.contains(event.target as Node)
    }
    // A key press is never part of a pointer press.
    const end = () => {
      closingPressRef.current = false
    }
    // The click ends the press; React Aria may still answer it, so wait for that.
    const onClick = () => setTimeout(end)

    document.addEventListener('pointerdown', onPointerDown, true)
    document.addEventListener('click', onClick, true)
    document.addEventListener('keydown', end, true)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown, true)
      document.removeEventListener('click', onClick, true)
      document.removeEventListener('keydown', end, true)
    }
  }, [triggerRef])

  return (next: boolean) => !(next && closingPressRef.current)
}
