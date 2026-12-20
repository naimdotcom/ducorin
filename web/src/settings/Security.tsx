import { ChevronLeft } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { apiDelete, apiPost, errorMessage, useApi } from '../api'
import IconLink from '../components/IconLink'
import { formatAgo, formatDate, formatDuration } from '../format'
import '../pages/settings.css'

type LoginSession = {
  id: number
  device: string
  ip: string
  method: 'password' | 'totp' | 'local'
  createdAt: string
  lastSeenAt: string
  current: boolean
}

const minimumPasswordLength = 10

export default function Security({ local, onSignedOut }: { local: boolean; onSignedOut: () => void }) {
  return (
    <main className="page settings-page">
      <header className="page-header">
        <IconLink href="/settings" label="Settings">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Security</h1>
      </header>

      <div className="settings-section-label">Logged-in devices</div>
      <Sessions onSignedOut={onSignedOut} />

      <div className="settings-section-label">Password</div>
      <ChangePassword local={local} />

      <div className="settings-section-label">Authenticator</div>
      <Authenticator local={local} />
    </main>
  )
}

function Sessions({ onSignedOut }: { onSignedOut: () => void }) {
  const sessions = useApi<LoginSession[]>('/api/auth/sessions')
  const [error, setError] = useState<string>()

  const signOut = async (session: LoginSession) => {
    try {
      await apiDelete(`/api/auth/sessions/${session.id}`)
      if (session.current) onSignedOut()
      else sessions.reload()
    } catch (caught) {
      setError(errorMessage(caught))
    }
  }

  const signOutOthers = async () => {
    try {
      await apiPost('/api/auth/sessions/revoke-others', {})
      sessions.reload()
    } catch (caught) {
      setError(errorMessage(caught))
    }
  }

  const list = sessions.data ?? []
  const hasOthers = list.some((session) => !session.current)

  return (
    <section className="ui-group">
      {sessions.loading && !sessions.data && (
        <div className="ui-row ui-row-flush">
          <span className="ui-row-sub">Loading devices…</span>
        </div>
      )}
      {sessions.data && list.length === 0 && (
        <div className="ui-row ui-row-flush">
          <span className="ui-row-sub">No phone or other device is signed in.</span>
        </div>
      )}
      {list.map((session) => (
        <div key={session.id} className="ui-row ui-row-flush security-session-row">
          <div className="ui-row-main">
            <div className="security-session-title">
              <span>{session.device}</span>
              {session.current && <span className="health-pill health-pill-ok">This device</span>}
            </div>
            <div className="ui-row-sub settings-wrap-sub">
              {session.ip} · {session.method === 'totp' ? 'authenticator' : session.method === 'local' ? 'this computer' : 'password'} · signed in{' '}
              {formatDate(session.createdAt)} · active {formatAgo(session.lastSeenAt)} · for{' '}
              {formatDuration(session.createdAt, session.lastSeenAt)}
            </div>
          </div>
          <button type="button" className="btn btn-danger btn-sm" onClick={() => signOut(session)}>
            Sign out
          </button>
        </div>
      ))}
      {hasOthers && (
        <div className="settings-group-footer">
          <button type="button" className="btn btn-danger btn-block" onClick={signOutOthers}>
            Sign out all other devices
          </button>
        </div>
      )}
      {(error || sessions.error) && (
        <p className="form-error settings-row-message">{error ?? sessions.error?.message}</p>
      )}
    </section>
  )
}

function ChangePassword({ local }: { local: boolean }) {
  const [proofMethod, setProofMethod] = useState<'password' | 'totp'>('password')
  const [proof, setProof] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmation, setConfirmation] = useState('')
  const [message, setMessage] = useState<{ text: string; ok: boolean }>()
  const [busy, setBusy] = useState(false)

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    if (newPassword.length < minimumPasswordLength) {
      setMessage({ text: `Password must be at least ${minimumPasswordLength} characters`, ok: false })
      return
    }
    if (newPassword !== confirmation) {
      setMessage({ text: "Passwords don't match", ok: false })
      return
    }
    setBusy(true)
    try {
      await apiPost('/api/auth/password', { method: proofMethod, secret: proof, newPassword })
      setMessage({ text: 'Password changed. All other devices were signed out.', ok: true })
      setProof('')
      setNewPassword('')
      setConfirmation('')
    } catch (caught) {
      setMessage({ text: errorMessage(caught), ok: false })
      setProof('')
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="ui-group settings-form-card">
      <form className="settings-form" onSubmit={onSubmit}>
        {!local && (
          <>
            {proofMethod === 'password' ? (
              <input
                className="settings-input"
                type="password"
                autoComplete="current-password"
                placeholder="Current password"
                value={proof}
                onChange={(event) => setProof(event.target.value)}
              />
            ) : (
              <input
                className="settings-input code-input"
                inputMode="numeric"
                autoComplete="one-time-code"
                placeholder="6-digit code"
                value={proof}
                onChange={(event) => setProof(event.target.value.replace(/\D/g, '').slice(0, 6))}
              />
            )}
            <button
              type="button"
              className="link-button align-start"
              onClick={() => {
                setProofMethod(proofMethod === 'password' ? 'totp' : 'password')
                setProof('')
              }}
            >
              {proofMethod === 'password' ? 'Use authenticator code instead' : 'Use current password instead'}
            </button>
          </>
        )}
        <input
          className="settings-input"
          type="password"
          autoComplete="new-password"
          placeholder={`New password (at least ${minimumPasswordLength} characters)`}
          value={newPassword}
          onChange={(event) => setNewPassword(event.target.value)}
        />
        <input
          className="settings-input"
          type="password"
          autoComplete="new-password"
          placeholder="Repeat new password"
          value={confirmation}
          onChange={(event) => setConfirmation(event.target.value)}
        />
        <p className="hint">All other devices will be signed out.</p>
        {message && <p className={message.ok ? 'form-success' : 'form-error'}>{message.text}</p>}
        <button
          type="submit"
          className="btn btn-primary btn-block"
          disabled={busy || (!local && !proof) || !newPassword || !confirmation}
        >
          {busy ? 'Changing…' : 'Change password'}
        </button>
      </form>
    </section>
  )
}

function Authenticator({ local }: { local: boolean }) {
  const [resetting, setResetting] = useState(false)
  const [code, setCode] = useState('')
  const [message, setMessage] = useState<{ text: string; ok: boolean }>()
  const [busy, setBusy] = useState(false)

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    setBusy(true)
    try {
      await apiPost('/api/auth/totp', { code })
      setMessage({ text: 'Authenticator reset. Codes from the old entry no longer work.', ok: true })
      setResetting(false)
      setCode('')
    } catch (caught) {
      setMessage({ text: errorMessage(caught), ok: false })
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="ui-group settings-form-card">
      {!local ? (
        <p className="hint">The authenticator can only be reset on your computer.</p>
      ) : !resetting ? (
        <div className="settings-form">
          <p className="hint">Reset if your phone was lost or the authenticator entry may have been copied.</p>
          {message && <p className={message.ok ? 'form-success' : 'form-error'}>{message.text}</p>}
          <button type="button" className="btn btn-secondary btn-block" onClick={() => setResetting(true)}>
            Reset authenticator
          </button>
        </div>
      ) : (
        <form className="settings-form" onSubmit={onSubmit}>
          <p className="hint">
            Scan this new code, then type the code it shows. The old entry keeps working until you confirm; delete it
            from your app afterwards.
          </p>
          <img className="qr small-qr" src="/api/totp/pending.png" alt="New authenticator QR code" />
          <input
            className="settings-input code-input"
            inputMode="numeric"
            autoComplete="one-time-code"
            placeholder="6-digit code"
            value={code}
            onChange={(event) => setCode(event.target.value.replace(/\D/g, '').slice(0, 6))}
          />
          {message && <p className={message.ok ? 'form-success' : 'form-error'}>{message.text}</p>}
          <button type="submit" className="btn btn-primary btn-block" disabled={busy || code.length !== 6}>
            {busy ? 'Confirming…' : 'Confirm new authenticator'}
          </button>
          <button type="button" className="btn btn-secondary btn-block" onClick={() => setResetting(false)}>
            Cancel
          </button>
        </form>
      )}
    </section>
  )
}
