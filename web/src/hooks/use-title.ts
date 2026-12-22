import { useEffect } from 'react'

/** Names the browser tab after the page, for as long as it is open. */
export function useTitle(title: string) {
  useEffect(() => {
    document.title = `${title} · TimeCodin`
    return () => {
      document.title = 'TimeCodin'
    }
  }, [title])
}
