import { useState } from 'react'

/** Copies text. Browsers only offer the clipboard on https and localhost, so
 * on a plain-http server this reports a failure the page can explain. */
export function useCopy() {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle')
  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      setState('copied')
      return true
    } catch {
      setState('failed')
      return false
    }
  }
  return { copy, copied: state === 'copied', failed: state === 'failed' }
}
