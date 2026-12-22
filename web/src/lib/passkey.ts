import { ApiError } from './api'

// Passkeys in the browser: turns the server's WebAuthn options into the
// browser's call, and the browser's answer back into JSON for the server.

const fromB64 = (s: string) => {
  const b = atob(s.replace(/-/g, '+').replace(/_/g, '/') + '==='.slice((s.length + 3) % 4))
  return Uint8Array.from(b, (c) => c.charCodeAt(0)).buffer
}

const toB64 = (buf: ArrayBuffer | null | undefined) => {
  if (!buf) return undefined
  let s = ''
  for (const c of new Uint8Array(buf)) s += String.fromCharCode(c)
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

/** Whether this browser can use passkeys at all. */
export const passkeysWork = () =>
  typeof window !== 'undefined' && !!window.PublicKeyCredential && window.isSecureContext

const ids = (list?: PublicKeyCredentialDescriptorJSON[]) =>
  list?.map((c) => ({ ...c, id: fromB64(c.id) }) as PublicKeyCredentialDescriptor)

/** Makes a new passkey from the server's options. */
export async function createPasskey(options: { publicKey: PublicKeyCredentialCreationOptionsJSON }) {
  const pk = options.publicKey
  const cred = (await navigator.credentials.create({
    publicKey: {
      ...pk,
      challenge: fromB64(pk.challenge),
      user: { ...pk.user, id: fromB64(pk.user.id) },
      excludeCredentials: ids(pk.excludeCredentials),
    } as PublicKeyCredentialCreationOptions,
  })) as PublicKeyCredential | null
  if (!cred) throw new Error('No passkey was made.')
  const r = cred.response as AuthenticatorAttestationResponse
  return {
    id: cred.id,
    rawId: toB64(cred.rawId),
    type: cred.type,
    authenticatorAttachment: cred.authenticatorAttachment ?? undefined,
    clientExtensionResults: cred.getClientExtensionResults(),
    response: {
      clientDataJSON: toB64(r.clientDataJSON),
      attestationObject: toB64(r.attestationObject),
      transports: r.getTransports?.() ?? [],
    },
  }
}

/** Signs the server's challenge with a passkey. */
export async function signWithPasskey(options: { publicKey: PublicKeyCredentialRequestOptionsJSON }) {
  const pk = options.publicKey
  const cred = (await navigator.credentials.get({
    publicKey: {
      ...pk,
      challenge: fromB64(pk.challenge),
      allowCredentials: ids(pk.allowCredentials),
    } as PublicKeyCredentialRequestOptions,
  })) as PublicKeyCredential | null
  if (!cred) throw new Error('No passkey was used.')
  const r = cred.response as AuthenticatorAssertionResponse
  return {
    id: cred.id,
    rawId: toB64(cred.rawId),
    type: cred.type,
    authenticatorAttachment: cred.authenticatorAttachment ?? undefined,
    clientExtensionResults: cred.getClientExtensionResults(),
    response: {
      clientDataJSON: toB64(r.clientDataJSON),
      authenticatorData: toB64(r.authenticatorData),
      signature: toB64(r.signature),
      userHandle: toB64(r.userHandle),
    },
  }
}

/** A message for a passkey that didn't work. Cancelling says nothing. */
function passkeyError(err: unknown): string | null {
  if (err instanceof DOMException && (err.name === 'NotAllowedError' || err.name === 'AbortError')) return null
  if (err instanceof DOMException && err.name === 'InvalidStateError') return 'That passkey is already on your account.'
  return err instanceof Error ? err.message : 'The passkey didn’t work.'
}

/** The server's words if it answered, else what the browser did. */
export const passkeyMessage = (err: unknown) => (err instanceof ApiError ? err.message : passkeyError(err))

/** "Chrome on macOS" from a browser's user agent. */
export function deviceName(ua: string): string {
  if (!ua) return 'Unknown device'
  const browser = /Edg\//.test(ua)
    ? 'Edge'
    : /Firefox\//.test(ua)
      ? 'Firefox'
      : /Chrome\//.test(ua)
        ? 'Chrome'
        : /Safari\//.test(ua)
          ? 'Safari'
          : ua.split(/[ /]/)[0]
  const os = /iPhone|iPad/.test(ua)
    ? 'iOS'
    : /Android/.test(ua)
      ? 'Android'
      : /Mac OS X|Macintosh/.test(ua)
        ? 'macOS'
        : /Windows/.test(ua)
          ? 'Windows'
          : /Linux/.test(ua)
            ? 'Linux'
            : ''
  return os ? `${browser} on ${os}` : browser
}

/** A name to suggest for a passkey made here. */
export function thisDevice() {
  if (typeof navigator === 'undefined') return 'Passkey'
  const ua = navigator.userAgent
  const known: [RegExp, string][] = [
    [/iPhone/, 'iPhone'],
    [/iPad/, 'iPad'],
    [/Android/, 'Android phone'],
    [/Mac/, 'Mac'],
    [/Windows/, 'Windows PC'],
  ]
  return known.find(([re]) => re.test(ua))?.[1] ?? 'Passkey'
}
