import {
  BarChart3,
  ChevronRight,
  Clock,
  Home,
  MonitorSmartphone,
  Puzzle,
  QrCode,
  Search,
  Settings,
  Wifi,
  WifiOff,
} from 'lucide-react'
import { Link } from 'wouter'
import { useApi } from '../api'
import { useAgents } from '../chat/useAgent'
import StopAllButton from '../components/StopAllButton'
import { useAttention, useLiveChanges } from '../live'
import type { DiagnosticsSummary, UsageReport } from '../types'
import { formatUSD } from '../usageFormat'
import './you.css'

function usageSubtitle(report: UsageReport | undefined): string {
  if (!report) return 'Plan limits and cost'
  const limits = report.planLimits
  if (limits?.rate_limits_available) {
    const parts: string[] = []
    if (limits.rate_limits.five_hour) {
      parts.push(`5h ${Math.round(limits.rate_limits.five_hour.utilization)}%`)
    }
    if (limits.rate_limits.seven_day) {
      parts.push(`weekly ${Math.round(limits.rate_limits.seven_day.utilization)}%`)
    }
    if (parts.length > 0) return parts.join(' · ')
  }
  return `Today ${formatUSD(report.today.costUsd)}`
}

export default function You() {
  const usage = useApi<UsageReport>('/api/usage')
  const diagnostics = useApi<DiagnosticsSummary>('/api/diagnostics')
  const agents = useAgents().data
  const attention = useAttention()
  useLiveChanges(usage.reload)

  const installedAgents = (agents ?? []).filter(
    (agent) => agent.state !== 'removed' && agent.state !== 'notInstalled',
  )
  const runningAgents = new Set<string>()
  if (attention.data) {
    for (const [key, isDucorin] of Object.entries(attention.data.ducorin)) {
      if (!isDucorin) continue
      runningAgents.add(attention.data.runs[key]?.agent || 'claude')
    }
  }
  const agentsSubtitle = (() => {
    if (!agents) return 'Manage installed agents'
    const parts: string[] = [`${installedAgents.length} installed`]
    if (runningAgents.size > 0) parts.push(`${runningAgents.size} running`)
    return parts.join(' · ')
  })()

  const checks = diagnostics.data?.checks ?? []
  const tailscaleCheck = checks.find((check) => check.id === 'tailscale')
  const failingChecks = checks.filter((check) => check.status !== 'ok').length

  const diagnosticsSubtitle = (() => {
    if (diagnostics.error) return 'Unable to run checks'
    if (!diagnostics.data) return 'Connection and health checks'
    if (failingChecks === 0) return 'All checks passing'
    return `${failingChecks} ${failingChecks === 1 ? 'check needs' : 'checks need'} attention`
  })()

  const isOffline = Boolean(diagnostics.error && attention.error)
  const connectionText = (() => {
    if (isOffline) return 'Unable to reach server'
    if (tailscaleCheck?.status === 'ok') return 'Tailscale · connected'
    if (tailscaleCheck) return 'Tailscale · not connected'
    if (diagnostics.error) return 'Connection status unavailable'
    return 'Checking connection…'
  })()

  return (
    <main className="page you-page">
      <header className="large-page-header">
        <h1 className="large-title">You</h1>
      </header>

      <section className="ui-group you-group" aria-label="Computer status">
        <div className="ui-row">
          <span className="ui-row-icon" aria-hidden="true">
            <Home size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">{diagnostics.data?.hostname || 'Your computer'}</div>
            <div className="ui-row-sub you-connection-sub">
              {isOffline || (tailscaleCheck && tailscaleCheck.status !== 'ok') ? (
                <WifiOff size={13} strokeWidth={1.9} aria-hidden="true" />
              ) : (
                <Wifi size={13} strokeWidth={1.9} aria-hidden="true" />
              )}
              <span>{connectionText}</span>
            </div>
          </div>
          {diagnostics.data || attention.data ? (
            <span className={`health-pill ${isOffline ? 'health-pill-error' : 'health-pill-ok'}`}>
              {isOffline ? 'Offline' : 'Online'}
            </span>
          ) : diagnostics.error ? (
            <span className="health-pill health-pill-error">Offline</span>
          ) : null}
        </div>
      </section>

      <section className="ui-group you-group" aria-label="Activity and search">
        <Link className="ui-row" href="/usage">
          <span className="ui-row-icon" aria-hidden="true">
            <BarChart3 size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Usage</div>
            <div className="ui-row-sub">{usageSubtitle(usage.data)}</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/history">
          <span className="ui-row-icon" aria-hidden="true">
            <Clock size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Approval history</div>
            <div className="ui-row-sub">Every decision, searchable</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/search">
          <span className="ui-row-icon" aria-hidden="true">
            <Search size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Search everything</div>
            <div className="ui-row-sub">All projects</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
      </section>

      <section className="ui-group you-group" aria-label="Settings and system">
        <Link className="ui-row" href="/settings/agents">
          <span className="ui-row-icon" aria-hidden="true">
            <Puzzle size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Agents</div>
            <div className="ui-row-sub">{agentsSubtitle}</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/settings">
          <span className="ui-row-icon" aria-hidden="true">
            <Settings size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Settings</div>
            <div className="ui-row-sub">Appearance, notifications, voice</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/diagnostics">
          <span className="ui-row-icon" aria-hidden="true">
            <Wifi size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Diagnostics</div>
            <div className="ui-row-sub">{diagnosticsSubtitle}</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/preview">
          <span className="ui-row-icon" aria-hidden="true">
            <MonitorSmartphone size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Preview</div>
            <div className="ui-row-sub">Open a local dev server</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
        <Link className="ui-row" href="/connect">
          <span className="ui-row-icon" aria-hidden="true">
            <QrCode size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Connect another phone</div>
          </div>
          <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
        </Link>
      </section>

      <section className="ui-group you-group" aria-label="Emergency controls">
        <StopAllButton variant="row" onStopped={attention.reload} />
      </section>
    </main>
  )
}
