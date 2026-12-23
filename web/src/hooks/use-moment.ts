import { useEffect, useState } from 'react'
import { lastSeen, markSeen } from '../lib/store'

/** Marks something reached since the last visit, once: "waiting" until the
 * element is in view, then "playing". A null value has nothing to mark. */
export function useMoment(key: string, value: string | null, isNews: (last: string | null) => boolean) {
  const [el, ref] = useState<Element | null>(null)
  const [moment, setMoment] = useState<'waiting' | 'playing' | undefined>(() =>
    value !== null && isNews(lastSeen(key)) ? 'waiting' : undefined,
  )
  useEffect(() => {
    if (value === null) return
    if (moment !== 'waiting') {
      markSeen(key, value)
      return
    }
    if (!el) return
    const view = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) setMoment('playing')
      },
      { threshold: 1 },
    )
    view.observe(el)
    return () => view.disconnect()
  }, [key, value, moment, el])
  return { ref, moment }
}
