import { useState, type FormEvent } from 'react'
import { apiPost, errorMessage } from '../api'
import AppMark from '../components/AppMark'

const minimumPasswordLength = 10

export default function Setup({ onDone }: { onDone: () => void }) {
  const [password, setPassword] = useState('')
  const [confirmation, setConfirmation] = useState('')
  const [code, setCode] = useState('')
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    if (password.length < minimumPasswordLength) {
      setError(`Password must be at least ${minimumPasswordLength} characters`)
      return
    }
    if (password !== confirmation) {
      setError("Passwords don't match")
      return
    }
    setBusy(true)
    setError(undefined)
    try {
      await apiPost('/api/setup', { password, code })
      window.history.replaceState(null, '', '/')
      onDone()
    } catch (caught) {
      setError(errorMessage(caught))
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="placeholder">
      <form className="auth-form setup-form" onSubmit={onSubmit}>
        <AppMark />
        <h1>Set up Tether</h1>
        <p className="hint">Your phone will log in with this password, or with a code from an authenticator app.</p>

        <h2>1. Password</h2>
        <input
          type="password"
          autoComplete="new-password"
          placeholder={`Password (at least ${minimumPasswordLength} characters)`}
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          autoFocus
        />
        <input
          type="password"
          autoComplete="new-password"
          placeholder="Repeat password"
          value={confirmation}
          onChange={(event) => setConfirmation(event.target.value)}
        />

        <h2>2. Authenticator</h2>
        <p className="hint">Scan with Google Authenticator, 1Password or a similar app, then type the code it shows.</p>
        <img className="qr" src="/api/totp/pending.png" alt="Authenticator QR code" />
        <input
          className="code-input"
          inputMode="numeric"
          autoComplete="one-time-code"
          placeholder="6-digit code"
          value={code}
          onChange={(event) => setCode(event.target.value.replace(/\D/g, '').slice(0, 6))}
        />

        {error && <p className="form-error">{error}</p>}
        <button type="submit" disabled={busy || !password || !confirmation || code.length !== 6}>
          Finish setup
        </button>
      </form>
    </main>
  )
}
