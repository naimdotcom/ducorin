import { useState, type FormEvent } from 'react'
import { apiPost, errorMessage } from '../api'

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
    <main className="setup-screen">
      <form className="auth-form setup-form" onSubmit={onSubmit}>
        <header className="setup-header">
          <button type="button" aria-label="Back" onClick={() => window.history.back()}>‹</button>
          <div><h1>First-run setup</h1><span>On your computer</span></div>
        </header>
        <div className="setup-progress" aria-label="Step 2 of 3"><i /><i /><i /></div>
        <div className="setup-content">
        <div className="setup-step">STEP 2 OF 3</div>
        <h2 className="setup-title">Add an authenticator</h2>
        <p className="hint setup-intro">Scan with Google Authenticator, 1Password or similar, then enter the 6 digit code.</p>

        <details className="setup-password"><summary>Password setup</summary>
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
        </details>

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
        <button className="setup-submit" type="submit" disabled={busy || !password || !confirmation || code.length !== 6}>
          Continue
        </button>
        </div>
      </form>
    </main>
  )
}
