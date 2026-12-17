import { ChevronLeft } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { Link } from 'wouter'
import { apiDelete, apiPost, errorMessage, useApi } from '../api'
import DrawerButton from '../components/DrawerButton'
import IconLink from '../components/IconLink'
import SetupChecklist from '../components/SetupChecklist'
import StopAllButton from '../components/StopAllButton'
import { formatAgo, formatDate, formatDuration } from '../format'
import Appearance from '../settings/Appearance'
import ClaudeCode from '../settings/ClaudeCode'
import Notifications from '../settings/Notifications'
import VoiceInput from '../settings/VoiceInput'
import type { ThemeChoice } from '../theme'
import './settings.css'

type Session = {
  id: number
  device: string
  ip: string
  method: 'password' | 'totp' | 'local'
  createdAt: string
  lastSeenAt: string
  current: boolean
}

const minimumPasswordLength = 10

type SettingsProps = {
  local: boolean
  onSignedOut: () => void
  theme: [ThemeChoice, (choice: ThemeChoice) => void]
}

export default function Settings({ local, onSignedOut, theme }: SettingsProps) {
  return (
    <main className="page settings-page">
      <header className="page-header">
        <DrawerButton />
        <IconLink href="/" label="Projects">
          <ChevronLeft size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <h1>Settings</h1>
      </header>
      <div className="settings-group">
        <h2 className="settings-group-heading">Appearance</h2>
        <Appearance theme={theme} />
      </div>

      <div className="settings-group">
        <h2 className="settings-group-heading">Notifications</h2>
        <Notifications local={local} />
      </div>

      <div className="settings-group">
        <h2 className="settings-group-heading">Voice</h2>
        <VoiceInput />
      </div>

      <div className="settings-group">
        <h2 className="settings-group-heading">Claude Code</h2>
        <ClaudeCode local={local} />
        <SetupChecklist local={local} alwaysShow />
      </div>

      <div className="settings-group">
        <h2 className="settings-group-heading">Security</h2>
        <Sessions onSignedOut={onSignedOut} />
        <ChangePassword local={local} />
        <Authenticator local={local} />
      </div>

      <div className="settings-group">
        <h2 className="settings-group-heading">Activity &amp; diagnostics</h2>
        <section className="card">
          <h2>Approval history</h2>
          <p className="hint settings-card-hint">
            See every permission request and how it was answered.
          </p>
          <Link className="secondary-button settings-card-link" href="/history">
            View approval history
          </Link>
        </section>
        <section className="card">
          <h2>Stop everything</h2>
          <p className="hint settings-card-hint">
            Interrupt and end every Claude process Tether runs, and deny every pending permission request.
          </p>
          <StopAllButton />
        </section>
        <section className="card">
          <h2>Diagnostics</h2>
          <p className="hint settings-card-hint">
            Check Tailscale, HTTPS, notifications, Claude Code, and recent logs.
          </p>
          <Link className="secondary-button settings-card-link" href="/diagnostics">
            Open diagnostics
          </Link>
        </section>
      </div>
      <button type="button" className="secondary-button" onClick={() => apiPost('/api/auth/logout', {}).finally(onSignedOut)}>
        Log out of this device
      </button>
    </main>
  )
}

function Sessions({ onSignedOut }: { onSignedOut: () => void }) {
  const sessions = useApi<Session[]>('/api/auth/sessions')
  const [error, setError] = useState<string>()

  const signOut = async (session: Session) => {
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

  return (
    <section className="card">
      <h2>Signed-in devices</h2>
      {sessions.data?.length === 0 && <p className="hint">No phone or other device is signed in.</p>}
      <ul className="session-list">
        {sessions.data?.map((session) => (
          <li key={session.id}>
            <div>
              <strong>{session.device}</strong>
              {session.current && <span className="tag">This device</span>}
              <div className="hint">
                {session.ip} · {session.method === 'totp' ? 'authenticator' : session.method === 'local' ? 'this computer' : 'password'} · signed in{' '}
                {formatDate(session.createdAt)} · active {formatAgo(session.lastSeenAt)} · for{' '}
                {formatDuration(session.createdAt, session.lastSeenAt)}
              </div>
            </div>
            <button type="button" className="link-button danger" onClick={() => signOut(session)}>
              Sign out
            </button>
          </li>
        ))}
      </ul>
      {(sessions.data?.length ?? 0) > 0 && (
        <button type="button" className="secondary-button danger" onClick={signOutOthers}>
          Sign out all other devices
        </button>
      )}
      {(error || sessions.error) && <p className="form-error">{error ?? sessions.error?.message}</p>}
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
    <section className="card">
      <h2>Change password</h2>
      <form className="auth-form wide" onSubmit={onSubmit}>
        {!local && (
          <>
            {proofMethod === 'password' ? (
              <input
                type="password"
                autoComplete="current-password"
                placeholder="Current password"
                value={proof}
                onChange={(event) => setProof(event.target.value)}
              />
            ) : (
              <input
                className="code-input"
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
          type="password"
          autoComplete="new-password"
          placeholder={`New password (at least ${minimumPasswordLength} characters)`}
          value={newPassword}
          onChange={(event) => setNewPassword(event.target.value)}
        />
        <input
          type="password"
          autoComplete="new-password"
          placeholder="Repeat new password"
          value={confirmation}
          onChange={(event) => setConfirmation(event.target.value)}
        />
        <p className="hint">All other devices will be signed out.</p>
        {message && <p className={message.ok ? 'form-success' : 'form-error'}>{message.text}</p>}
        <button type="submit" disabled={busy || (!local && !proof) || !newPassword || !confirmation}>
          Change password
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

  if (!local) {
    return (
      <section className="card">
        <h2>Authenticator</h2>
        <p className="hint">The authenticator can only be reset on your computer.</p>
      </section>
    )
  }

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
    <section className="card">
      <h2>Authenticator</h2>
      {!resetting ? (
        <>
          <p className="hint">Reset if your phone was lost or the authenticator entry may have been copied.</p>
          {message && <p className={message.ok ? 'form-success' : 'form-error'}>{message.text}</p>}
          <button type="button" className="secondary-button" onClick={() => setResetting(true)}>
            Reset authenticator
          </button>
        </>
      ) : (
        <form className="auth-form wide" onSubmit={onSubmit}>
          <p className="hint">
            Scan this new code, then type the code it shows. The old entry keeps working until you confirm; delete it
            from your app afterwards.
          </p>
          <img className="qr small-qr" src="/api/totp/pending.png" alt="New authenticator QR code" />
          <input
            className="code-input"
            inputMode="numeric"
            autoComplete="one-time-code"
            placeholder="6-digit code"
            value={code}
            onChange={(event) => setCode(event.target.value.replace(/\D/g, '').slice(0, 6))}
          />
          {message && <p className={message.ok ? 'form-success' : 'form-error'}>{message.text}</p>}
          <button type="submit" disabled={busy || code.length !== 6}>
            Confirm new authenticator
          </button>
          <button type="button" className="link-button" onClick={() => setResetting(false)}>
            Cancel
          </button>
        </form>
      )}
    </section>
  )
}
