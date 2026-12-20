import { ChevronDown, ChevronLeft, ChevronRight } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { Link } from 'wouter'
import { apiDelete, apiPost, errorMessage, useApi } from '../api'
import { claudeAgentId, offers, useAgent } from '../chat/useAgent'
import DrawerButton from '../components/DrawerButton'
import IconLink from '../components/IconLink'
import SetupChecklist from '../components/SetupChecklist'
import StopAllButton from '../components/StopAllButton'
import { formatAgo, formatDate, formatDuration } from '../format'
import Addons from '../settings/Addons'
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
  const agent = useAgent(claudeAgentId)
  return (
    <main className="page settings-page">
      <header className="page-header">
        <DrawerButton />
        <IconLink href="/" label="Projects">
          <ChevronLeft size={22} strokeWidth={1.8} aria-hidden="true" />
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
        <h2 className="settings-group-heading">{agent?.name ?? 'Claude Code'}</h2>
        {offers(agent, 'outsideSessions') && <ClaudeCode local={local} />}
        <div className="settings-checklist-wrap">
          <SetupChecklist local={local} alwaysShow />
        </div>
      </div>

      {local && (
        <div className="settings-group">
          <h2 className="settings-group-heading">Add-ons</h2>
          <Addons />
        </div>
      )}

      <div className="settings-group">
        <h2 className="settings-group-heading">Security</h2>
        <section className="settings-card">
          <Sessions onSignedOut={onSignedOut} />
          <ChangePassword local={local} />
          <Authenticator local={local} />
        </section>
      </div>

      <div className="settings-group">
        <h2 className="settings-group-heading">Activity &amp; diagnostics</h2>
        <section className="settings-card">
          <Link className="settings-row settings-row-link" href="/history">
            <div className="settings-row-main">
              <div className="settings-row-title">Approval history</div>
              <div className="settings-row-sub">Every permission request and how it was answered</div>
            </div>
            <ChevronRight size={18} strokeWidth={1.8} className="settings-row-chevron" aria-hidden="true" />
          </Link>
          <Link className="settings-row settings-row-link" href="/diagnostics">
            <div className="settings-row-main">
              <div className="settings-row-title">Diagnostics</div>
              <div className="settings-row-sub">Tailscale, HTTPS, notifications, hooks and logs</div>
            </div>
            <ChevronRight size={18} strokeWidth={1.8} className="settings-row-chevron" aria-hidden="true" />
          </Link>
          <Link className="settings-row settings-row-link" href="/connect">
            <div className="settings-row-main">
              <div className="settings-row-title">Connect your phone</div>
              <div className="settings-row-sub">Pair a new device with QR code</div>
            </div>
            <ChevronRight size={18} strokeWidth={1.8} className="settings-row-chevron" aria-hidden="true" />
          </Link>
          <div className="settings-row">
            <div className="settings-row-main">
              <div className="settings-row-title">Stop everything</div>
              <div className="settings-row-sub">End every running Claude session and deny pending requests</div>
            </div>
            <StopAllButton />
          </div>
        </section>
      </div>

      <div className="settings-logout-wrap">
        <button
          type="button"
          className="secondary-button settings-logout-btn"
          onClick={() => apiPost('/api/auth/logout', {}).finally(onSignedOut)}
        >
          Log out of this device
        </button>
      </div>
    </main>
  )
}

function Sessions({ onSignedOut }: { onSignedOut: () => void }) {
  const sessions = useApi<Session[]>('/api/auth/sessions')
  const [open, setOpen] = useState(false)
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

  const count = sessions.data?.length ?? 0
  const subtitle =
    count === 0
      ? 'No other devices signed in'
      : count === 1
        ? 'This device only'
        : `This device + ${count - 1} more`

  return (
    <>
      <button
        type="button"
        className="settings-row settings-row-button"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        <div className="settings-row-main">
          <div className="settings-row-title">Logged-in devices</div>
          <div className="settings-row-sub">{subtitle}</div>
        </div>
        {open ? (
          <ChevronDown size={18} strokeWidth={1.8} className="settings-row-chevron" aria-hidden="true" />
        ) : (
          <ChevronRight size={18} strokeWidth={1.8} className="settings-row-chevron" aria-hidden="true" />
        )}
      </button>

      {open && (
        <div className="settings-row-panel">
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
          {count > 0 && (
            <button type="button" className="secondary-button danger settings-panel-action" onClick={signOutOthers}>
              Sign out all other devices
            </button>
          )}
          {(error || sessions.error) && <p className="form-error">{error ?? sessions.error?.message}</p>}
        </div>
      )}
    </>
  )
}

function ChangePassword({ local }: { local: boolean }) {
  const [open, setOpen] = useState(false)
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
    <>
      <button
        type="button"
        className="settings-row settings-row-button"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        <div className="settings-row-main">
          <div className="settings-row-title">Change password</div>
        </div>
        {open ? (
          <ChevronDown size={18} strokeWidth={1.8} className="settings-row-chevron" aria-hidden="true" />
        ) : (
          <ChevronRight size={18} strokeWidth={1.8} className="settings-row-chevron" aria-hidden="true" />
        )}
      </button>

      {open && (
        <div className="settings-row-panel">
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
        </div>
      )}
    </>
  )
}

function Authenticator({ local }: { local: boolean }) {
  const [open, setOpen] = useState(false)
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
    <>
      <button
        type="button"
        className="settings-row settings-row-button"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        <div className="settings-row-main">
          <div className="settings-row-title">Authenticator</div>
          <div className="settings-row-sub">
            {local ? 'Reset TOTP authenticator' : 'Can only be reset on your computer'}
          </div>
        </div>
        {open ? (
          <ChevronDown size={18} strokeWidth={1.8} className="settings-row-chevron" aria-hidden="true" />
        ) : (
          <ChevronRight size={18} strokeWidth={1.8} className="settings-row-chevron" aria-hidden="true" />
        )}
      </button>

      {open && (
        <div className="settings-row-panel">
          {!local ? (
            <p className="hint">The authenticator can only be reset on your computer.</p>
          ) : !resetting ? (
            <>
              <p className="hint">Reset if your phone was lost or the authenticator entry may have been copied.</p>
              {message && <p className={message.ok ? 'form-success' : 'form-error'}>{message.text}</p>}
              <button
                type="button"
                className="secondary-button settings-panel-action"
                onClick={() => setResetting(true)}
              >
                Reset authenticator
              </button>
            </>
          ) : (
            <form className="auth-form wide" onSubmit={onSubmit}>
              <p className="hint">
                Scan this new code, then type the code it shows. The old entry keeps working until you confirm; delete
                it from your app afterwards.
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
        </div>
      )}
    </>
  )
}
