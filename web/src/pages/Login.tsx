import { useState, type FormEvent } from 'react'
import { apiPost, errorMessage } from '../api'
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
    if (secret) logIn(secret)
  }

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
    <main className="login-page">
      <form className="login-form" onSubmit={onSubmit}>
        <div className="login-brand"><svg width="44" height="44" viewBox="0 0 48 48" fill="none" stroke="currentColor" strokeWidth="4" strokeLinecap="round" aria-hidden="true"><circle cx="15" cy="24" r="9"/><circle cx="33" cy="24" r="9"/></svg><span>Tether</span></div>
        {method === 'password' ? <label className="login-field"><span>Password</span><input type="password" autoComplete="current-password" value={secret} onChange={(event) => setSecret(event.target.value)} autoFocus disabled={busy} /></label> : <label className="login-field"><span>Authenticator code</span><input className="login-code" inputMode="numeric" autoComplete="one-time-code" value={secret} onChange={(event) => onCodeChange(event.target.value)} autoFocus disabled={busy} /></label>}
        {error && <p className="login-error">{error}</p>}
        <button className="login-submit" type="submit" disabled={busy || !secret}>Sign in</button>
        <button type="button" className="login-switch" onClick={switchMethod}>{method === 'password' ? 'Use authenticator' : 'Use password'}</button>
        <p className="login-footnote">Private. Runs on your computer, over your Tailscale network.</p>
      </form>
    </main>
  )
}
