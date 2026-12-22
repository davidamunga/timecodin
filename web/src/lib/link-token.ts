import { useEffect, useState } from 'react'

/**
 * Reads the one-use token from an email link (".../reset#token=…"), then
 * drops it from the address bar so it isn't left in history or shared by
 * copying the URL. Runs only in the browser: the page shell is also rendered
 * at build time. Undefined while reading, null when there is none.
 */
export function useLinkToken(): string | null | undefined {
  const [token, setToken] = useState<string | null | undefined>(undefined)
  useEffect(() => {
    const t = new URLSearchParams(window.location.hash.slice(1)).get('token')
    setToken(t && /^[0-9a-f]{64}$/.test(t) ? t : null)
    if (window.location.hash) history.replaceState(history.state, '', window.location.pathname + window.location.search)
  }, [])
  return token
}

export const MISSING_CODE = 'This link is missing its code. Open it straight from the email.'
