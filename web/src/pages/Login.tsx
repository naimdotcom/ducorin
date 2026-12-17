import { useState, type FormEvent } from 'react'
import { apiPost, errorMessage } from '../api'
import AppMark from '../components/AppMark'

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
    if (secret) logIn(secret)
  }

  // A full 6-digit code logs in right away, without pressing the button.
  const onCodeChange = (value: string) => {
    const digits = value.replace(/\D/g, '').slice(0, codeLength)
    setSecret(digits)
    if (digits.length === codeLength && !busy) logIn(digits)
  }

  const switchMethod = () => {
    setMethod(method === 'password' ? 'totp' : 'password')
    setSecret('')
    setError(undefined)
  }

  return (
    <main className="placeholder">
      <form className="auth-form" onSubmit={onSubmit}>
        <AppMark />
        <h1>Tether</h1>
        {method === 'password' ? (
          <>
            <input
              type="password"
              autoComplete="current-password"
              placeholder="Password"
              value={secret}
              onChange={(event) => setSecret(event.target.value)}
              autoFocus
              disabled={busy}
            />
            <button type="submit" disabled={busy || !secret}>
              Log in
            </button>
          </>
        ) : (
          <input
            className="code-input"
            inputMode="numeric"
            autoComplete="one-time-code"
            placeholder="6-digit code"
            value={secret}
            onChange={(event) => onCodeChange(event.target.value)}
            autoFocus
            disabled={busy}
          />
        )}
        {error && <p className="form-error">{error}</p>}
        <button type="button" className="link-button" onClick={switchMethod}>
          {method === 'password' ? 'Use authenticator' : 'Use password'}
        </button>
      </form>
    </main>
  )
}
