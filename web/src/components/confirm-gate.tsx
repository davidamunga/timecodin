import { useEffect, useRef, useState } from 'react'
import { Button, ButtonLink } from '@/components/base/buttons/button'
import { InputBase } from '@/components/base/input/input'
import { Modal, ModalBody, ModalFooter, ModalHeader } from '@/components/base/modal/modal'
import { useAction } from '../hooks/use-action'
import { api, setConfirmHandler } from '../lib/api'
import { passkeyMessage, passkeysWork, signWithPasskey } from '../lib/passkey'
import { FormError } from './ui/feedback'

type Ways = Awaited<ReturnType<typeof api.confirmStatus>>

/** Risky changes (forwarding, webhooks, tokens, admin actions) need a recent
 * confirmation. When the server asks for one, this dialog takes the password,
 * a code from the authenticator app, or a fresh outside sign-in, and the
 * change is tried again. Mounted once, at the root. */
export function ConfirmGate() {
  const [ways, setWays] = useState<Ways | null>(null)
  const settle = useRef<((ok: boolean) => void) | null>(null)

  useEffect(() => {
    setConfirmHandler(async () => {
      try {
        const w = await api.confirmStatus()
        if (w.fresh) return true
        setWays(w)
      } catch {
        return false
      }
      return new Promise<boolean>((resolve) => (settle.current = resolve))
    })
    return () => setConfirmHandler(null)
  }, [])

  const close = (ok: boolean) => {
    settle.current?.(ok)
    settle.current = null
    setWays(null)
  }

  return (
    <Modal isOpen={ways !== null} onOpenChange={(open) => !open && close(false)}>
      <ModalHeader
        title="Confirm it’s you"
        description="This change could hand your account or your data to someone else, so TimeCodin checks first. You won’t be asked again for 10 minutes."
      />
      <ModalBody className="grid gap-3">{ways && <Proofs ways={ways} onConfirmed={() => close(true)} />}</ModalBody>
      <ModalFooter>
        <Button variant="secondary" onClick={() => close(false)}>
          Cancel
        </Button>
      </ModalFooter>
    </Modal>
  )
}

function Proofs({ ways, onConfirmed }: { ways: Ways; onConfirmed: () => void }) {
  const typed = useAction(api.confirm, { onSuccess: onConfirmed })
  const passkey = useAction(
    async () => {
      const { ceremony, options } = await api.beginPasskeyConfirm()
      await api.passkeyConfirm(ceremony, await signWithPasskey(options))
    },
    { onSuccess: onConfirmed, describe: passkeyMessage },
  )
  const busy = typed.busy || passkey.busy
  const none = !ways.password && !ways.two_factor && !ways.passkey && ways.providers.length === 0
  const here = window.location.pathname + window.location.search

  return (
    <>
      {ways.passkey && passkeysWork() && (
        <Button disabled={busy} onClick={() => passkey.run()}>
          Use a passkey
        </Button>
      )}
      {ways.password && (
        <ProofForm
          label="Your password"
          type="password"
          autoComplete="current-password"
          autoFocus
          busy={busy}
          onSubmit={(password) => typed.run({ password })}
        />
      )}
      {ways.two_factor && (
        <ProofForm
          label="Code from your authenticator app"
          inputMode="numeric"
          autoComplete="one-time-code"
          autoFocus={!ways.password}
          busy={busy}
          onSubmit={(code) => typed.run({ code })}
        />
      )}
      {ways.providers.map((p) => (
        <ButtonLink
          key={p.id}
          variant="secondary"
          href={`/api/auth/oauth/${encodeURIComponent(p.id)}?confirm=1&return=${encodeURIComponent(here)}`}
        >
          Sign in again with {p.name}
        </ButtonLink>
      ))}
      {ways.providers.length > 0 && (
        <p className="muted small">Signing in again brings you back to this page; make the change once more.</p>
      )}
      {none && <p className="small">Sign out and in again, then make the change within 10 minutes.</p>}
      <FormError>{typed.error ?? passkey.error}</FormError>
    </>
  )
}

type ProofFormProps = {
  label: string
  busy: boolean
  onSubmit: (value: string) => void
} & Pick<React.ComponentProps<'input'>, 'type' | 'inputMode' | 'autoComplete' | 'autoFocus'>

function ProofForm({ label, busy, onSubmit, ...input }: ProofFormProps) {
  const [value, setValue] = useState('')
  return (
    <form
      className="flex gap-2.5"
      onSubmit={(e) => {
        e.preventDefault()
        onSubmit(value)
      }}
    >
      <InputBase
        {...input}
        value={value}
        onChange={(e) => setValue(e.currentTarget.value)}
        placeholder={label}
        aria-label={label}
      />
      <Button type="submit" disabled={busy || !value}>
        Confirm
      </Button>
    </form>
  )
}
