import { apiPost } from './api'

// Passkeys need https on a real name (the Tailscale address), and a browser that turns the server's
// JSON options into a passkey request by itself (Chrome 129+, Safari 18+, Firefox 119+).
export function passkeysSupported(): boolean {
  return (
    window.isSecureContext &&
    typeof window.PublicKeyCredential !== 'undefined' &&
    typeof PublicKeyCredential.parseCreationOptionsFromJSON === 'function' &&
    typeof PublicKeyCredential.parseRequestOptionsFromJSON === 'function'
  )
}

// The browser throws NotAllowedError when the person cancels or the device has no screen lock.
function cancelled(caught: unknown): boolean {
  return caught instanceof DOMException && (caught.name === 'NotAllowedError' || caught.name === 'AbortError')
}

export async function addPasskey(name: string, password: string, code: string): Promise<void> {
  const options = await apiPost<{ publicKey: PublicKeyCredentialCreationOptionsJSON }>(
    '/api/auth/passkeys/add/begin',
    { name, password, code },
  )
  let credential: Credential | null
  try {
    credential = await navigator.credentials.create({
      publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey),
    })
  } catch (caught) {
    if (cancelled(caught)) throw new Error('No passkey was added. You cancelled, or this device has no screen lock.', { cause: caught })
    throw caught
  }
  if (!(credential instanceof PublicKeyCredential)) throw new Error('No passkey was added. Try again.')
  await apiPost('/api/auth/passkeys/add/finish', credential.toJSON())
}

export async function signInWithPasskey(): Promise<void> {
  const options = await apiPost<{ publicKey: PublicKeyCredentialRequestOptionsJSON }>('/api/auth/passkeys/login/begin', {})
  let credential: Credential | null
  try {
    credential = await navigator.credentials.get({
      publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(options.publicKey),
    })
  } catch (caught) {
    if (cancelled(caught)) throw new Error('Passkey sign-in was cancelled. Try again, or use your password and code.', { cause: caught })
    throw caught
  }
  if (!(credential instanceof PublicKeyCredential)) throw new Error('No passkey was chosen. Try again.')
  await apiPost('/api/auth/passkeys/login/finish', credential.toJSON())
}
