'use client'

import type { RefObject } from 'react'
import { useEffect } from 'react'

/**
 * React Aria moves focus into an overlay when it mounts. One that is opened
 * again while it is still fading out was never unmounted, so focus stays on
 * the trigger and Escape does nothing. This moves it in, and leaves an overlay
 * that already took focus alone.
 */
export function useFocusOnReopen(isOpen: boolean, ref: RefObject<HTMLElement | null>, first?: string) {
  useEffect(() => {
    if (!isOpen) return
    const frame = requestAnimationFrame(() => {
      const box = ref.current
      if (!box || box.contains(document.activeElement)) return
      const target = first ? box.querySelector<HTMLElement>(first) : box
      target?.focus({ preventScroll: true })
    })
    return () => cancelAnimationFrame(frame)
  }, [isOpen, ref, first])
}
