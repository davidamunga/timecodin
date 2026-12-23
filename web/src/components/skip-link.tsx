import { Button } from '@/components/base/buttons/button'

function skip() {
  const main = document.querySelector('main')
  if (!main) return
  main.tabIndex = -1
  main.focus()
}

/** For the keyboard: jumps past the bar at the top. Seen only when focused. */
export const SkipLink = () => (
  <Button className="fixed top-2 left-1/2 z-50 -translate-x-1/2 not-focus:-translate-y-20" onClick={skip}>
    Skip to content
  </Button>
)
