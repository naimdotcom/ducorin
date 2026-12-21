import {
  AlertTriangle,
  Bell,
  Check,
  ChevronLeft,
  ChevronRight,
  Copy,
  FileText,
  Puzzle,
  RefreshCw,
  Shield,
  Wifi,
} from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Link } from 'wouter'
import { errorMessage, useApi } from '../api'
import Sheet from '../chat/Sheet'
import IconLink from '../components/IconLink'
import { formatDate } from '../format'
import './diagnostics.css'

type DiagnosticStatus = 'ok' | 'warning' | 'problem'

type DiagnosticCheck = {
  id: string
  label: string
  status: DiagnosticStatus
  detail: string
  fixHint?: string
}

type SendFailure = {
  time: string
  channel: string
  target?: string
  status?: number
  error: string
}

type DiagnosticsReport = {
  generatedAt: string
  checks: DiagnosticCheck[]
  recentFailures: SendFailure[]
  logTail: string[]
}

const connectionIds = new Set([
  'ducorin',
  'tailscale',
  'certificate',
  'push_subscriptions',
  'quiet_hours',
  'notification_failures',
])

const statusLabels: Record<DiagnosticStatus, string> = {
  ok: 'OK',
  warning: 'Warning',
  problem: 'Problem',
}

function checkIcon(check: DiagnosticCheck): ReactNode {
  if (check.status !== 'ok') {
    return <AlertTriangle size={20} strokeWidth={1.85} aria-hidden="true" />
  }
  switch (check.id) {
    case 'tailscale':
      return <Wifi size={20} strokeWidth={1.85} aria-hidden="true" />
    case 'certificate':
      return <Shield size={20} strokeWidth={1.85} aria-hidden="true" />
    case 'push_subscriptions':
    case 'quiet_hours':
    case 'notification_failures':
      return <Bell size={20} strokeWidth={1.85} aria-hidden="true" />
    default:
      return <Puzzle size={20} strokeWidth={1.85} aria-hidden="true" />
  }
}

function fixHref(check: DiagnosticCheck): string | undefined {
  if (check.id === 'hooks' || check.id === 'claude' || !connectionIds.has(check.id)) {
    return '/settings/agents'
  }
  if (check.id === 'push_subscriptions' || check.id === 'quiet_hours' || check.id === 'notification_failures') {
    return '/settings/notifications'
  }
  return undefined
}

function formatReportText(report: DiagnosticsReport, includeLogs: boolean): string {
  const lines: string[] = [
    `Ducorin Diagnostics (${report.generatedAt})`,
    '',
    ...report.checks.map((check) => {
      const base = `[${statusLabels[check.status]}] ${check.label}: ${check.detail}`
      return check.fixHint ? `${base}\n  Hint: ${check.fixHint}` : base
    }),
  ]
  if (report.recentFailures.length > 0) {
    lines.push('', 'Recent notification failures:')
    for (const failure of report.recentFailures) {
      const target = failure.target ? ` (${failure.target})` : ''
      const status = failure.status ? ` [HTTP ${failure.status}]` : ''
      lines.push(`- ${failure.time} ${failure.channel}${target}${status}: ${failure.error}`)
    }
  }
  if (includeLogs) {
    lines.push('', 'Log tail (redacted):')
    if (report.logTail.length === 0) {
      lines.push('(no log lines)')
    } else {
      lines.push(...report.logTail)
    }
  }
  return lines.join('\n')
}

export default function Diagnostics() {
  const diagnostics = useApi<DiagnosticsReport>('/api/diagnostics')
  const [expandedFix, setExpandedFix] = useState<string>()
  const [logOpen, setLogOpen] = useState(false)
  const [includeLogs, setIncludeLogs] = useState(false)
  const [copied, setCopied] = useState(false)
  const [copyError, setCopyError] = useState<string>()

  const copyReport = async () => {
    if (!diagnostics.data) return
    setCopyError(undefined)
    try {
      await navigator.clipboard.writeText(formatReportText(diagnostics.data, includeLogs))
      setCopied(true)
    } catch (caught) {
      setCopyError(errorMessage(caught))
    }
  }

  const refresh = () => {
    setCopied(false)
    diagnostics.reload()
  }

  const report = diagnostics.data
  const checks = report?.checks ?? []
  const failingCount = checks.filter((check) => check.status !== 'ok').length
  const subtitle = !report
    ? diagnostics.error
      ? 'Unable to run checks'
      : 'Running checks…'
    : failingCount === 0
      ? 'All checks passing'
      : `${failingCount} ${failingCount === 1 ? 'check needs' : 'checks need'} attention`

  const connectionChecks = checks.filter((check) => connectionIds.has(check.id))
  const agentChecks = checks.filter((check) => !connectionIds.has(check.id))

  const renderCheckRow = (check: DiagnosticCheck) => {
    const isOk = check.status === 'ok'
    const isExpanded = expandedFix === check.id
    const targetHref = !isOk ? fixHref(check) : undefined

    return (
      <div key={check.id} className="diagnostics-check-wrap">
        <div className="ui-row">
          <span className="ui-row-icon" aria-hidden="true">
            {checkIcon(check)}
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">{check.label}</div>
            <div className="ui-row-sub diagnostics-detail">{check.detail}</div>
          </div>
          {isOk ? (
            <span className="health-pill health-pill-ok">OK</span>
          ) : check.fixHint ? (
            <button
              type="button"
              className="diagnostics-fix-btn"
              aria-expanded={isExpanded}
              onClick={() => setExpandedFix((current) => (current === check.id ? undefined : check.id))}
            >
              Fix
            </button>
          ) : targetHref ? (
            <Link className="diagnostics-fix-btn" href={targetHref}>
              Fix
            </Link>
          ) : (
            <span className="diagnostics-fix-label">Fix</span>
          )}
        </div>
        {isExpanded && check.fixHint && (
          <div className="diagnostics-fix-panel">
            <p className="hint">{check.fixHint}</p>
            {targetHref && (
              <Link className="link-button diagnostics-fix-link" href={targetHref}>
                Open settings
              </Link>
            )}
          </div>
        )}
      </div>
    )
  }

  return (
    <main className="page diagnostics-page">
      <header className="page-header diagnostics-header">
        <IconLink href="/you" label="You">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <div className="diagnostics-header-text">
          <h1>Diagnostics</h1>
          <div className="diagnostics-header-sub">{subtitle}</div>
        </div>
        <button
          type="button"
          className="icon-button"
          onClick={refresh}
          disabled={diagnostics.loading}
          aria-label="Refresh diagnostics"
          title="Refresh diagnostics"
        >
          <RefreshCw size={18} strokeWidth={1.85} aria-hidden="true" />
        </button>
      </header>

      {diagnostics.error && <p className="form-error diagnostics-message">{diagnostics.error.message}</p>}

      {report && (
        <>
          {connectionChecks.length > 0 && (
            <>
              <div className="diagnostics-section-label">Connection</div>
              <section className="ui-group" aria-label="Connection checks">
                {connectionChecks.map(renderCheckRow)}
              </section>
            </>
          )}

          {agentChecks.length > 0 && (
            <>
              <div className="diagnostics-section-label">Agents</div>
              <section className="ui-group" aria-label="Agent checks">
                {agentChecks.map(renderCheckRow)}
              </section>
            </>
          )}

          {report.recentFailures.length > 0 && (
            <>
              <div className="diagnostics-section-label">Recent notification failures</div>
              <section className="ui-group" aria-label="Recent notification failures">
                {report.recentFailures.map((failure, index) => (
                  <div key={`${failure.time}-${index}`} className="ui-row ui-row-flush">
                    <div className="ui-row-main">
                      <div className="ui-row-title">
                        {failure.channel}
                        {failure.target ? ` · ${failure.target}` : ''}
                        {failure.status ? ` · HTTP ${failure.status}` : ''}
                      </div>
                      <div className="ui-row-sub diagnostics-detail">
                        {formatDate(failure.time)} — {failure.error}
                      </div>
                    </div>
                  </div>
                ))}
              </section>
            </>
          )}

          <div className="diagnostics-section-label">Logs</div>
          <section className="ui-group" aria-label="Logs">
            <button type="button" className="ui-row" onClick={() => setLogOpen(true)}>
              <span className="ui-row-icon" aria-hidden="true">
                <FileText size={20} strokeWidth={1.8} />
              </span>
              <div className="ui-row-main">
                <div className="ui-row-title">Server log</div>
                <div className="ui-row-sub">
                  {report.logTail.length === 0
                    ? 'No log lines recorded yet'
                    : `Last ${report.logTail.length} ${report.logTail.length === 1 ? 'line' : 'lines'}`}
                </div>
              </div>
              <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
            </button>
          </section>

          <div className="diagnostics-actions">
            <label className="diagnostics-include-logs">
              <input
                type="checkbox"
                checked={includeLogs}
                onChange={(event) => {
                  setCopied(false)
                  setIncludeLogs(event.target.checked)
                }}
              />
              <span>Include log tail</span>
            </label>
            <button type="button" className="btn btn-secondary btn-sm" onClick={() => void copyReport()}>
              {copied ? <Check size={15} strokeWidth={2.2} aria-hidden="true" /> : <Copy size={15} strokeWidth={1.8} aria-hidden="true" />}
              <span>{copied ? 'Copied' : 'Copy report'}</span>
            </button>
          </div>
          {copyError && <p className="form-error">{copyError}</p>}

          {logOpen && (
            <Sheet title="Server log" tall onClose={() => setLogOpen(false)}>
              <div className="diagnostics-log-sheet">
                {report.logTail.length === 0 ? (
                  <p className="hint">No log lines recorded yet.</p>
                ) : (
                  <pre className="diagnostics-log">{report.logTail.join('\n')}</pre>
                )}
              </div>
            </Sheet>
          )}
        </>
      )}
    </main>
  )
}
