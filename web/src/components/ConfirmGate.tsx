import { useEffect, useRef, useState } from 'react'
import { Dialog, DialogBackdrop, DialogContent, DialogTitle } from '@ui-sdk/react/dialog'
import { Input } from '@ui-sdk/react/input'
import { api, ApiError, setConfirmHandler } from '../lib/api'
import { passkeyError, passkeysWork, signWithPasskey } from '../lib/passkey'

type Ways = Awaited<ReturnType<typeof api.confirmStatus>>

/** Risky changes (forwarding, webhooks, tokens, admin actions) need a recent
 * confirmation. When the server asks for one, this dialog takes the password,
 * a code from the authenticator app, or a fresh outside sign-in, and the
 * change is tried again. Mounted once, at the root. */
export function ConfirmGate() {
  const [ways, setWays] = useState<Ways | null>(null)
  const settle = useRef<((ok: boolean) => void) | null>(null)
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    setConfirmHandler(async () => {
      let w: Ways
      try {
        w = await api.confirmStatus()
      } catch {
        return false
      }
      if (w.fresh) return true
      setPassword('')
      setCode('')
      setError(null)
      setWays(w)
      return new Promise<boolean>((resolve) => (settle.current = resolve))
    })
    return () => setConfirmHandler(null)
  }, [])

  const close = (ok: boolean) => {
    settle.current?.(ok)
    settle.current = null
    setWays(null)
  }

  const submit = async (proof: { password?: string; code?: string }) => {
    setBusy(true)
    setError(null)
    try {
      await api.confirm(proof)
      close(true)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Something went wrong')
    } finally {
      setBusy(false)
    }
  }

  const withPasskey = async () => {
    setBusy(true)
    setError(null)
    try {
      const { ceremony, options } = await api.beginPasskeyConfirm()
      await api.passkeyConfirm(ceremony, await signWithPasskey(options))
      close(true)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : passkeyError(err))
    } finally {
      setBusy(false)
    }
  }

  // Read in the browser only: the page shell is also rendered at build time.
  const here = typeof window === 'undefined' ? '/' : window.location.pathname + window.location.search
  return (
    <Dialog open={ways !== null} onOpenChange={(open) => !open && close(false)}>
      <DialogBackdrop />
      <DialogContent className="sheet">
        <div className="sheet-pad" style={{ display: 'grid', gap: '1rem' }}>
          <DialogTitle>Confirm it’s you</DialogTitle>
          <p className="muted small" style={{ margin: 0 }}>
            This change could hand your account or your data to someone else, so TimeCodin checks first. You won’t be
            asked again for 10 minutes.
          </p>
          {ways?.passkey && passkeysWork() && (
            <button type="button" className="btn btn-primary btn-sm" disabled={busy} onClick={withPasskey}>
              Use a passkey
            </button>
          )}
          {ways?.password && (
            <form
              style={{ display: 'flex', gap: '0.6rem' }}
              onSubmit={(e) => {
                e.preventDefault()
                submit({ password })
              }}
            >
              <Input
                type="password"
                autoFocus
                value={password}
                onChange={(e) => setPassword(e.currentTarget.value)}
                autoComplete="current-password"
                placeholder="Your password"
                aria-label="Your password"
              />
              <button type="submit" className="btn btn-primary btn-sm" disabled={busy || !password}>
                Confirm
              </button>
            </form>
          )}
          {ways?.two_factor && (
            <form
              style={{ display: 'flex', gap: '0.6rem' }}
              onSubmit={(e) => {
                e.preventDefault()
                submit({ code })
              }}
            >
              <Input
                inputMode="numeric"
                autoFocus={!ways.password}
                value={code}
                onChange={(e) => setCode(e.currentTarget.value)}
                autoComplete="one-time-code"
                placeholder="Code from your authenticator app"
                aria-label="Code from your authenticator app"
              />
              <button type="submit" className="btn btn-sm" disabled={busy || !code}>
                Confirm
              </button>
            </form>
          )}
          {ways?.providers.map((p) => (
            <a
              key={p.id}
              className="btn btn-sm"
              href={`/api/auth/oauth/${encodeURIComponent(p.id)}?confirm=1&return=${encodeURIComponent(here)}`}
            >
              Sign in again with {p.name}
            </a>
          ))}
          {ways && ways.providers.length > 0 && (
            <p className="muted small" style={{ margin: 0 }}>
              Signing in again brings you back to this page; make the change once more.
            </p>
          )}
          {ways && !ways.password && !ways.two_factor && !ways.passkey && ways.providers.length === 0 && (
            <p className="small" style={{ margin: 0 }}>
              Sign out and in again, then make the change within 10 minutes.
            </p>
          )}
          {error && (
            <p className="field-error" role="alert" style={{ margin: 0 }}>
              {error}
            </p>
          )}
          <div>
            <button type="button" className="btn btn-quiet btn-sm" onClick={() => close(false)}>
              Cancel
            </button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
