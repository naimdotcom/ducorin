import {
  Bell,
  ChevronLeft,
  ChevronRight,
  Clock,
  FileText,
  Mic,
  Puzzle,
  QrCode,
  Shield,
  ShieldCheck,
  Sparkles,
  Wifi,
} from 'lucide-react'
import { Link } from 'wouter'
import { apiPost, useApi } from '../api'
import type { ArtifactSettings } from '../chat/artifactHelpers'
import { agentName, useAgents } from '../chat/useAgent'
import IconLink from '../components/IconLink'
import { InstallRow } from '../components/InstallPrompt'
import Appearance from '../settings/Appearance'
import type { ThemeState } from '../theme'
import type { CommitMessageSettings } from '../types'
import { getStoredVoiceEngine, resolveVoiceEngine, type SpeechStatus } from '../voice'
import './settings.css'

type NotificationSummary = {
  preferences: {
    quietHoursEnabled: boolean
    quietHoursStart: string
    quietHoursEnd: string
  }
}

type ClaudeConnection = { connected: boolean }
type LoginSession = { id: number; current: boolean }

type SettingsProps = {
  onSignedOut: () => void
  theme: ThemeState
}

export default function Settings({ onSignedOut, theme }: SettingsProps) {
  const notifications = useApi<NotificationSummary>('/api/notifications')
  const speech = useApi<SpeechStatus>('/api/speech')
  const agents = useAgents().data
  const claudeConnection = useApi<ClaudeConnection>('/api/claude-connection')
  const commitMsgSettings = useApi<CommitMessageSettings>('/api/git/commit-message-settings')
  const artifactSettings = useApi<ArtifactSettings>('/api/artifacts/settings')
  const sessions = useApi<LoginSession[]>('/api/auth/sessions')

  const notificationsSubtitle = (() => {
    const prefs = notifications.data?.preferences
    if (!prefs) return 'Alerts and quiet hours'
    return prefs.quietHoursEnabled
      ? `Quiet hours ${prefs.quietHoursStart}–${prefs.quietHoursEnd}`
      : 'Quiet hours off'
  })()

  const voiceSubtitle = (() => {
    const stored = getStoredVoiceEngine()
    const selected = stored ?? resolveVoiceEngine(speech.data)
    if (selected === 'whistle' && speech.data?.installed) return 'On-device model ready'
    if (speech.data?.installed) return 'Browser speech · Whistle ready'
    return 'Browser speech'
  })()

  const agentsSubtitle = (() => {
    const installedCount = (agents ?? []).filter(
      (agent) => agent.state !== 'removed' && agent.state !== 'notInstalled',
    ).length
    const parts: string[] = []
    if (agents) parts.push(`${installedCount} ${installedCount === 1 ? 'agent' : 'agents'}`)
    if (claudeConnection.data) {
      parts.push(claudeConnection.data.connected ? 'hooks connected' : 'hooks off')
    }
    return parts.length > 0 ? parts.join(' · ') : 'Manage agents and hooks'
  })()

  const commitMsgSubtitle = (() => {
    const prefs = commitMsgSettings.data
    if (!prefs) return 'Agent and model for drafting'
    const chosen = prefs.agent
      ? agents?.find((agent) => agent.id === prefs.agent)
      : undefined
    const label = prefs.agent ? (chosen ? agentName(chosen) : prefs.agent) : 'Auto'
    return prefs.model ? `${label} · ${prefs.model}` : `${label} · default model`
  })()

  const artifactsSubtitle = (() => {
    const prefs = artifactSettings.data
    if (!prefs) return '.md & .html preview on phone'
    if (!prefs.enabled) return 'Off'
    return prefs.allowHtmlScripts ? '.md & .html · scripts allowed' : '.md & .html · static HTML'
  })()

  const securitySubtitle = (() => {
    if (!sessions.data) return 'Sessions, password, authenticator'
    const otherCount = sessions.data.filter((session) => !session.current).length
    if (otherCount === 0) return 'This device only'
    return `${otherCount} other ${otherCount === 1 ? 'device' : 'devices'}`
  })()

  return (
    <main className="page settings-page">
      <header className="page-header">
        <IconLink href="/you" label="You">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Settings</h1>
      </header>

      <InstallRow />

      <div className="settings-section-label">Appearance</div>
      <Appearance theme={theme} />

      <div className="settings-section-label">Preferences</div>
      <section className="ui-group" aria-label="Preferences">
        <Link className="ui-row" href="/settings/notifications">
          <span className="ui-row-icon" aria-hidden="true">
            <Bell size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Notifications</div>
            <div className="ui-row-sub">{notificationsSubtitle}</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/settings/voice">
          <span className="ui-row-icon" aria-hidden="true">
            <Mic size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Voice</div>
            <div className="ui-row-sub">{voiceSubtitle}</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/settings/commit-messages">
          <span className="ui-row-icon" aria-hidden="true">
            <Sparkles size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Commit messages</div>
            <div className="ui-row-sub">{commitMsgSubtitle}</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/settings/artifacts">
          <span className="ui-row-icon" aria-hidden="true">
            <FileText size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Artifacts</div>
            <div className="ui-row-sub">{artifactsSubtitle}</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/settings/auto-rules">
          <span className="ui-row-icon" aria-hidden="true">
            <ShieldCheck size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Auto-rules</div>
            <div className="ui-row-sub">Allow chosen requests without asking</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/settings/agents">
          <span className="ui-row-icon" aria-hidden="true">
            <Puzzle size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Agents &amp; hooks</div>
            <div className="ui-row-sub">{agentsSubtitle}</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
      </section>

      <div className="settings-section-label">Account</div>
      <section className="ui-group" aria-label="Account">
        <Link className="ui-row" href="/settings/security">
          <span className="ui-row-icon" aria-hidden="true">
            <Shield size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Security</div>
            <div className="ui-row-sub">{securitySubtitle}</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/connect">
          <span className="ui-row-icon" aria-hidden="true">
            <QrCode size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Connect another phone</div>
            <div className="ui-row-sub">Pair with QR code</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
      </section>

      <div className="settings-section-label">Support</div>
      <section className="ui-group" aria-label="Support">
        <Link className="ui-row" href="/diagnostics">
          <span className="ui-row-icon" aria-hidden="true">
            <Wifi size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Diagnostics</div>
            <div className="ui-row-sub">Tailscale, HTTPS, hooks, logs</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/history">
          <span className="ui-row-icon" aria-hidden="true">
            <Clock size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Approval history</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
      </section>

      <div className="settings-logout-wrap">
        <button
          type="button"
          className="btn btn-secondary btn-block settings-logout-btn"
          onClick={() => apiPost('/api/auth/logout', {}).finally(onSignedOut)}
        >
          Log out of this device
        </button>
      </div>
    </main>
  )
}
