import { CheckCircle2, Circle, X } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { Link } from 'wouter'
import { apiPost, errorMessage, useApi } from '../api'
import { useAgents } from '../chat/useAgent'
import { currentSubscription, pushSupport, turnOnPush } from '../push'
import './setupChecklist.css'

const dismissedStorageKey = 'ducorin.setupChecklistDismissed'

type DiagnosticStatus = 'ok' | 'warning' | 'problem'

type DiagnosticCheck = {
  id: string
  status: DiagnosticStatus
  detail: string
}

type DiagnosticsReport = {
  checks: DiagnosticCheck[]
}

type LoginSession = {
  id: number
  method: 'password' | 'totp' | 'local'
}

type NotificationStatus = {
  publicKey: string
  tailscaleHttps: boolean
}

type ChecklistItem = {
  id: string
  label: string
  done: boolean
  fix?: ReactNode
}

type DevicePushState = 'checking' | 'on' | 'off' | 'blocked' | 'insecure' | 'unsupported'

function initialDevicePushState(): DevicePushState {
  const support = pushSupport()
  if (support !== 'ready') return support
  return Notification.permission === 'denied' ? 'blocked' : 'checking'
}

export default function SetupChecklist({ local, alwaysShow = false }: { local: boolean; alwaysShow?: boolean }) {
  const [dismissed, setDismissed] = useState(() => localStorage.getItem(dismissedStorageKey) === '1')
  const shouldFetch = alwaysShow || !dismissed
  const diagnostics = useApi<DiagnosticsReport>(shouldFetch ? '/api/diagnostics' : null)
  const sessions = useApi<LoginSession[]>(shouldFetch ? '/api/auth/sessions' : null)
  const notifications = useApi<NotificationStatus>(shouldFetch && !local ? '/api/notifications' : null)

  const agents = useAgents().data
  const [devicePush, setDevicePush] = useState<DevicePushState>(initialDevicePushState)
  const [connectingClaude, setConnectingClaude] = useState(false)
  const [enablingPush, setEnablingPush] = useState(false)
  const [actionError, setActionError] = useState<string>()

  useEffect(() => {
    if (local || devicePush !== 'checking') return
    currentSubscription().then(
      (subscription) => setDevicePush(subscription && Notification.permission === 'granted' ? 'on' : 'off'),
      () => setDevicePush('off'),
    )
  }, [local, devicePush])

  if (!alwaysShow && dismissed) return null
  if (!diagnostics.data || !sessions.data) {
    if (!alwaysShow) return null
    return (
      <section className="card">
        <div className="setup-checklist-head">
          <div className="setup-checklist-title">
            <h2>Setup checklist</h2>
          </div>
        </div>
        {diagnostics.error ? <p className="form-error">{diagnostics.error.message}</p> : <p className="hint">Checking setup…</p>}
      </section>
    )
  }

  const checkById = (id: string) => diagnostics.data?.checks.find((check) => check.id === id)
  const tailscaleOk = checkById('tailscale')?.status === 'ok'
  const certOk = checkById('certificate')?.status === 'ok'
  const hooksOk = checkById('hooks')?.status === 'ok'
  const phoneSignedIn = !local || sessions.data.some((session) => session.method !== 'local')
  const serverPushOk = checkById('push_subscriptions')?.status === 'ok'
  const notificationsOk = local ? serverPushOk : devicePush === 'on' || (serverPushOk && devicePush !== 'off')

  const connectClaude = async () => {
    setConnectingClaude(true)
    setActionError(undefined)
    try {
      await apiPost('/api/claude-connection', {})
      diagnostics.reload()
    } catch (caught) {
      setActionError(errorMessage(caught))
    } finally {
      setConnectingClaude(false)
    }
  }

  const enableNotifications = async () => {
    if (!notifications.data?.publicKey) return
    setEnablingPush(true)
    setActionError(undefined)
    try {
      await turnOnPush(notifications.data.publicKey)
      setDevicePush('on')
      diagnostics.reload()
    } catch (caught) {
      setDevicePush(Notification.permission === 'denied' ? 'blocked' : 'off')
      setActionError(errorMessage(caught))
    } finally {
      setEnablingPush(false)
    }
  }

  const canEnablePushHere = !local && devicePush === 'off' && Boolean(notifications.data?.publicKey)

  const claudeOn = agents?.some((agent) => agent.protocol === 'claude' && agent.state === 'ready') ?? false

  const items: ChecklistItem[] = [
    {
      id: 'agent',
      label: 'A coding agent is ready',
      done: agents?.some((agent) => agent.state === 'ready') ?? false,
      fix: (
        <>
          <span>Turn one on, or install its program.</span>
          <Link className="setup-checklist-link" href="/settings/agents">
            Open Agents
          </Link>
        </>
      ),
    },
    {
      id: 'tailscale',
      label: 'Tailscale connected',
      done: tailscaleOk,
      fix: (
        <>
          <span>Install Tailscale on this computer and sign in, then follow Connect your phone on Home.</span>
          <a className="setup-checklist-link" href="https://tailscale.com/download" target="_blank" rel="noreferrer">
            Get Tailscale
          </a>
        </>
      ),
    },
    {
      id: 'certificate',
      label: 'HTTPS certificate ready',
      done: certOk,
      fix: (
        <>
          <span>Enable HTTPS Certificates in Tailscale DNS settings.</span>
          <a className="setup-checklist-link" href="https://login.tailscale.com/admin/dns" target="_blank" rel="noreferrer">
            Tailscale DNS
          </a>
        </>
      ),
    },
    ...(claudeOn
      ? [
          {
          id: 'hooks',
          label: 'Claude Code connected (hooks)',
          done: hooksOk,
          fix: local ? (
            <button
              type="button"
              className="primary-button setup-checklist-action"
              disabled={connectingClaude}
              onClick={connectClaude}
            >
              {connectingClaude ? 'Connecting…' : 'Connect Claude Code'}
            </button>
          ) : (
            <>
              <span>Connect Claude Code from Settings on your computer.</span>
              <Link className="setup-checklist-link" href="/settings/agents">
                Open Agents
              </Link>
            </>
          ),
          },
        ]
      : []),
    {
      id: 'phone',
      label: 'Phone signed in',
      done: phoneSignedIn,
      fix: (
        <>
          <span>Open Ducorin on your phone over Tailscale and sign in.</span>
          <Link className="setup-checklist-link" href="/connect">
            Show QR code
          </Link>
        </>
      ),
    },
    {
      id: 'notifications',
      label: 'Notifications allowed',
      done: notificationsOk,
      fix: canEnablePushHere ? (
        <button
          type="button"
          className="primary-button setup-checklist-action"
          disabled={enablingPush}
          onClick={enableNotifications}
        >
          {enablingPush ? 'Enabling…' : 'Enable notifications'}
        </button>
      ) : (
        <>
          <span>
            {!local && devicePush === 'blocked'
              ? 'Allow notifications for this site in your browser settings.'
              : !local && devicePush === 'insecure'
                ? 'Open Ducorin over HTTPS so your browser allows notifications.'
                : 'Open Ducorin on your phone over HTTPS and enable notifications.'}
          </span>
          <Link className="setup-checklist-link" href="/settings/notifications">
            Notification settings
          </Link>
        </>
      ),
    },
  ]

  const doneCount = items.filter((item) => item.done).length
  const allDone = doneCount === items.length

  if (!alwaysShow && allDone) return null

  const dismiss = () => {
    localStorage.setItem(dismissedStorageKey, '1')
    setDismissed(true)
  }

  const restoreOnProjects = () => {
    localStorage.removeItem(dismissedStorageKey)
    setDismissed(false)
  }

  return (
    <section className="card" aria-label="Setup checklist">
      <div className="setup-checklist-head">
        <div className="setup-checklist-title">
          <h2>Setup checklist</h2>
          <span className="setup-checklist-count">
            {doneCount}/{items.length}
          </span>
        </div>
        {!alwaysShow && (
          <button
            type="button"
            className="setup-checklist-dismiss"
            onClick={dismiss}
            aria-label="Dismiss setup checklist"
            title="Dismiss"
          >
            <X size={16} strokeWidth={2} aria-hidden="true" />
          </button>
        )}
      </div>

      <ul className="setup-checklist-list">
        {items.map((item) => (
          <li key={item.id} className={`setup-checklist-item ${item.done ? 'setup-checklist-item-done' : ''}`}>
            {item.done ? (
              <CheckCircle2 size={18} strokeWidth={2} className="setup-checklist-icon setup-checklist-icon-done" aria-hidden="true" />
            ) : (
              <Circle size={18} strokeWidth={1.75} className="setup-checklist-icon setup-checklist-icon-todo" aria-hidden="true" />
            )}
            <div className="setup-checklist-body">
              <span className="setup-checklist-label">{item.label}</span>
              {!item.done && item.fix && <div className="setup-checklist-fix">{item.fix}</div>}
            </div>
          </li>
        ))}
      </ul>

      {actionError && <p className="form-error setup-checklist-error">{actionError}</p>}

      {alwaysShow && dismissed && !allDone && (
        <div className="setup-checklist-footer">
          <span className="hint">Hidden on the Projects page.</span>
          <button type="button" className="link-button" onClick={restoreOnProjects}>
            Show on Projects
          </button>
        </div>
      )}
    </section>
  )
}
