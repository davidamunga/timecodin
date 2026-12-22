import { useEffect } from 'react'

/** Names the browser tab after the page while it is open. For pages that
 * search engines read, use the title internal/api/head.go gives them. */
export function useTitle(title: string | undefined) {
  useEffect(() => {
    if (!title) return
    document.title = title.startsWith('TimeCodin') ? title : `${title} · TimeCodin`
    return () => {
      document.title = 'TimeCodin'
    }
  }, [title])
}
