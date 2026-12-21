import { Check, ChevronLeft } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { apiPost, errorMessage } from '../api'
import CodeBoxes from '../components/CodeBoxes'
import './login.css'
import './setup.css'

const minimumPasswordLength = 10

type SetupStep = 'overview' | 'credentials'

export default function Setup({ onDone }: { onDone: () => void }) {
  const [step, setStep] = useState<SetupStep>('overview')
  const [password, setPassword] = useState('')
  const [confirmation, setConfirmation] = useState('')
  const [code, setCode] = useState('')
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)

  const passwordDone = password.length >= minimumPasswordLength && password === confirmation
  const codeDone = code.length === 6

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

  if (step === 'overview') {
    const items = [
      { label: 'Create a password', done: passwordDone },
      { label: 'Add an authenticator', done: codeDone },
      { label: 'Connect Tailscale', done: false },
      { label: 'Install Claude Code hooks', done: false },
    ]

    return (
      <main className="auth-screen">
        <div className="auth-screen-inner">
          <div className="auth-screen-main">
            <div className="auth-tile" aria-hidden="true">T</div>
            <h1 className="auth-large-title">Set up Ducorin on this computer</h1>
            <p className="auth-subtitle">
              Four quick steps. You can finish Tailscale and hooks after signing in.
            </p>

            <section className="ui-group setup-checklist-group" aria-label="Setup steps">
              {items.map((item) => (
                <div key={item.label} className="ui-row ui-row-flush setup-step-row">
                  <span className={`setup-step-circle${item.done ? ' is-done' : ''}`} aria-hidden="true">
                    {item.done && <Check size={14} strokeWidth={2.8} />}
                  </span>
                  <span className="ui-row-title">{item.label}</span>
                </div>
              ))}
            </section>
          </div>

          <div className="auth-screen-footer">
            <button
              type="button"
              className="btn btn-primary btn-block auth-submit-btn"
              onClick={() => setStep('credentials')}
            >
              Continue
            </button>
          </div>
        </div>
      </main>
    )
  }

  return (
    <main className="auth-screen">
      <form className="auth-screen-inner" onSubmit={onSubmit}>
        <div className="auth-screen-main setup-credentials-main">
          <button
            type="button"
            className="setup-back-btn"
            onClick={() => {
              setError(undefined)
              setStep('overview')
            }}
          >
            <ChevronLeft size={20} strokeWidth={1.9} aria-hidden="true" />
            <span>Back</span>
          </button>

          <h1 className="auth-large-title">Password &amp; authenticator</h1>
          <p className="auth-subtitle">
            Set a password, scan the QR code with your authenticator app, and enter the 6-digit code.
          </p>

          <div className="setup-fields">
            <input
              type="password"
              className="login-password-input"
              autoComplete="new-password"
              placeholder={`Password (at least ${minimumPasswordLength} characters)`}
              aria-label="New password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              autoFocus
            />
            <input
              type="password"
              className="login-password-input"
              autoComplete="new-password"
              placeholder="Repeat password"
              aria-label="Repeat password"
              value={confirmation}
              onChange={(event) => setConfirmation(event.target.value)}
            />
          </div>

          <div className="setup-qr-wrap">
            <img className="setup-qr" src="/api/totp/pending.png" alt="Authenticator QR code" />
          </div>

          <CodeBoxes
            value={code}
            onChange={setCode}
            disabled={busy}
            label="Authenticator code"
          />

          {error && <p className="login-error">{error}</p>}
        </div>

        <div className="auth-screen-footer">
          <button
            className="btn btn-primary btn-block auth-submit-btn"
            type="submit"
            disabled={busy || !password || !confirmation || !codeDone}
          >
            {busy ? 'Setting up…' : 'Continue'}
          </button>
        </div>
      </form>
    </main>
  )
}
