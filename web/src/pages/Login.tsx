import { useState, type FormEvent } from 'react'
import { apiPost, errorMessage } from '../api'
import CodeBoxes from '../components/CodeBoxes'
import './login.css'

type Method = 'password' | 'totp'
const codeLength = 6

export default function Login({ onLoggedIn }: { onLoggedIn: () => void }) {
  const [method, setMethod] = useState<Method>('password')
  const [secret, setSecret] = useState('')
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)

  const logIn = async (value: string) => {
    setBusy(true)
    setError(undefined)
    try {
      await apiPost('/api/auth/login', { method, secret: value })
      onLoggedIn()
    } catch (caught) {
      setError(errorMessage(caught))
      setSecret('')
    } finally {
      setBusy(false)
    }
  }

  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    if (secret) void logIn(secret)
  }

  const onCodeChange = (digits: string) => {
    setSecret(digits)
    if (digits.length === codeLength && !busy) void logIn(digits)
  }

  const switchMethod = () => {
    setMethod(method === 'password' ? 'totp' : 'password')
    setSecret('')
    setError(undefined)
  }

  return (
    <main className="auth-screen">
      <form className="auth-screen-inner" onSubmit={onSubmit}>
        <div className="auth-screen-main">
          <div className="auth-tile" aria-hidden="true">T</div>
          <h1 className="auth-large-title">Welcome back</h1>
          <p className="auth-subtitle">Sign in to Tether on this computer</p>

          {method === 'password' ? (
            <label className="login-field">
              <span className="sr-only">Password</span>
              <input
                type="password"
                className="login-password-input"
                autoComplete="current-password"
                placeholder="Password"
                value={secret}
                onChange={(event) => setSecret(event.target.value)}
                autoFocus
                disabled={busy}
              />
            </label>
          ) : (
            <CodeBoxes
              value={secret}
              onChange={onCodeChange}
              length={codeLength}
              disabled={busy}
              autoFocus
              label="Authenticator code"
            />
          )}

          {error && <p className="login-error">{error}</p>}

          <button type="button" className="login-switch" onClick={switchMethod} disabled={busy}>
            {method === 'password' ? 'Use authenticator code instead' : 'Use password instead'}
          </button>
        </div>

        <div className="auth-screen-footer">
          <button className="btn btn-primary btn-block auth-submit-btn" type="submit" disabled={busy || !secret}>
            {busy ? 'Signing in…' : 'Sign in'}
          </button>
          <p className="login-footnote">Private. Runs on your computer, over Tailscale.</p>
        </div>
      </form>
    </main>
  )
}
