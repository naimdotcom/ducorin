import { useState, type FormEvent } from 'react'
import { apiPost, errorMessage } from '../api'
import CodeBoxes from '../components/CodeBoxes'
import { passkeysSupported, signInWithPasskey } from '../passkeys'
import './login.css'

type Method = 'password' | 'totp'
const codeLength = 6

type LoginProps = {
  factors: 'both' | 'either'
  // passkeys is true when at least one passkey is set up on this computer's Ducorin.
  passkeys: boolean
  onLoggedIn: () => void
}

export default function Login({ factors, passkeys, onLoggedIn }: LoginProps) {
  const [method, setMethod] = useState<Method>('password')
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)

  const showPassword = factors === 'both' || method === 'password'
  const showCode = factors === 'both' || method === 'totp'
  const canSubmit =
    factors === 'both'
      ? password.length > 0 && code.length === codeLength
      : method === 'password'
        ? password.length > 0
        : code.length > 0

  const logIn = async (nextPassword: string, nextCode: string) => {
    setBusy(true)
    setError(undefined)
    const body =
      factors === 'both'
        ? { password: nextPassword, code: nextCode }
        : method === 'password'
          ? { password: nextPassword, code: '' }
          : { password: '', code: nextCode }
    try {
      await apiPost('/api/auth/login', body)
      onLoggedIn()
    } catch (caught) {
      setError(errorMessage(caught))
      if (factors === 'both' || method === 'totp') {
        setCode('')
      } else {
        setPassword('')
      }
    } finally {
      setBusy(false)
    }
  }

  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    if (canSubmit && !busy) void logIn(password, code)
  }

  const onCodeChange = (digits: string) => {
    setCode(digits)
    if (digits.length === codeLength && !busy && (factors === 'either' || password.length > 0)) {
      void logIn(password, digits)
    }
  }

  const showPasskey = passkeys && passkeysSupported()

  const logInWithPasskey = async () => {
    setBusy(true)
    setError(undefined)
    try {
      await signInWithPasskey()
      onLoggedIn()
    } catch (caught) {
      setError(errorMessage(caught))
    } finally {
      setBusy(false)
    }
  }

  const switchMethod = () => {
    setMethod(method === 'password' ? 'totp' : 'password')
    setPassword('')
    setCode('')
    setError(undefined)
  }

  return (
    <main className="auth-screen">
      <form className="auth-screen-inner" onSubmit={onSubmit}>
        <div className="auth-screen-main">
          <div className="auth-tile" aria-hidden="true">T</div>
          <h1 className="auth-large-title">Welcome back</h1>
          <p className="auth-subtitle">Sign in to Ducorin on this computer</p>

          {showPassword && (
            <label className="login-field">
              <span className="sr-only">Password</span>
              <input
                type="password"
                className="login-password-input"
                autoComplete="current-password"
                placeholder="Password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                autoFocus
                disabled={busy}
              />
            </label>
          )}

          {showCode && (
            <CodeBoxes
              value={code}
              onChange={onCodeChange}
              length={codeLength}
              disabled={busy}
              autoFocus={factors === 'either'}
              label="Authenticator code"
            />
          )}

          {error && <p className="login-error">{error}</p>}

          {factors === 'either' && (
            <button type="button" className="login-switch" onClick={switchMethod} disabled={busy}>
              {method === 'password' ? 'Use authenticator code instead' : 'Use password instead'}
            </button>
          )}
        </div>

        <div className="auth-screen-footer">
          {showPasskey && (
            <button
              type="button"
              className="btn btn-secondary btn-block auth-submit-btn"
              disabled={busy}
              onClick={() => void logInWithPasskey()}
            >
              Sign in with passkey
            </button>
          )}
          <button className="btn btn-primary btn-block auth-submit-btn" type="submit" disabled={busy || !canSubmit}>
            {busy ? 'Signing in…' : 'Sign in'}
          </button>
          <p className="login-footnote">Private. Runs on your computer, over Tailscale.</p>
        </div>
      </form>
    </main>
  )
}
