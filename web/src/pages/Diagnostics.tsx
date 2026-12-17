import { Check, ChevronLeft, Copy, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { errorMessage, useApi } from '../api'
import DrawerButton from '../components/DrawerButton'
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

const statusLabels: Record<DiagnosticStatus, string> = {
  ok: 'OK',
  warning: 'Warning',
  problem: 'Problem',
}

function formatReportText(report: DiagnosticsReport, includeLogs: boolean): string {
  const lines: string[] = [
    `Tether Diagnostics (${report.generatedAt})`,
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
  const [includeLogs, setIncludeLogs] = useState(false)
  const [copied, setCopied] = useState(false)
  const [copyError, setCopyError] = useState<string>()

  const copyReport = async () => {
    if (!diagnostics.data) return
    setCopyError(undefined)
    try {
      await navigator.clipboard.writeText(formatReportText(diagnostics.data, includeLogs))
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch (caught) {
      setCopyError(errorMessage(caught))
    }
  }

  return (
      <main className="page diagnostics-page">
      <header className="page-header">
        <DrawerButton />
        <IconLink href="/settings" label="Settings">
          <ChevronLeft size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <h1>Diagnostics</h1>
        <button
          type="button"
          className="icon-button"
          onClick={diagnostics.reload}
          disabled={diagnostics.loading}
          aria-label="Refresh diagnostics"
          title="Refresh diagnostics"
        >
          <RefreshCw size={18} strokeWidth={1.75} aria-hidden="true" />
        </button>
      </header>

      {diagnostics.error && <p className="form-error diagnostics-message">{diagnostics.error.message}</p>}
      {diagnostics.loading && !diagnostics.data && <p className="hint diagnostics-message">Running checks…</p>}

      {diagnostics.data && (
        <>
          <section className="diagnostics-summary" aria-label="Setup checklist">
            <div className="diagnostics-summary-head"><strong>Setup checklist</strong><span>{diagnostics.data.checks.filter((check) => check.status === 'ok').length} of {diagnostics.data.checks.length}</span></div>
            <div className="diagnostics-progress"><span style={{ width: `${diagnostics.data.checks.length ? diagnostics.data.checks.filter((check) => check.status === 'ok').length / diagnostics.data.checks.length * 100 : 0}%` }} /></div>
          </section>
          <h2 className="diagnostics-section-label">Checks</h2>
          <ul className="diagnostics-checks">
            {diagnostics.data.checks.map((check) => (
              <li key={check.id} className="diagnostics-check">
                <div className="diagnostics-check-main">
                  <div className="diagnostics-check-title">{check.label}</div>
                  <p className="diagnostics-detail">{check.detail}</p>
                  {check.fixHint && <p className="diagnostics-hint">{check.fixHint}</p>}
                </div>
                <span className={`diagnostics-badge diagnostics-badge-${check.status}`}>
                  {statusLabels[check.status]}
                </span>
              </li>
            ))}
          </ul>

          <div className="diagnostics-actions">
            <label className="choice">
              <input
                type="checkbox"
                checked={includeLogs}
                onChange={(event) => setIncludeLogs(event.target.checked)}
              />
              Include log tail
            </label>
            <button type="button" className="secondary-button" onClick={copyReport}>
              {copied ? <Check size={16} strokeWidth={2} aria-hidden="true" /> : <Copy size={16} strokeWidth={1.75} aria-hidden="true" />}
              {copied ? 'Copied' : 'Copy report'}
            </button>
          </div>
          {copyError && <p className="form-error">{copyError}</p>}

          {diagnostics.data.recentFailures.length > 0 && (
            <section className="card">
              <h2>Recent notification failures</h2>
              <ul className="diagnostics-failures">
                {diagnostics.data.recentFailures.map((failure, index) => (
                  <li key={`${failure.time}-${index}`} className="diagnostics-failure-item">
                    <div>
                      <strong>{failure.channel}</strong>
                      {failure.target && ` · ${failure.target}`}
                      {failure.status ? ` · HTTP ${failure.status}` : ''}
                    </div>
                    <div className="hint">
                      {formatDate(failure.time)} — {failure.error}
                    </div>
                  </li>
                ))}
              </ul>
            </section>
          )}

          <section className="card">
            <h2>Log tail</h2>
            {diagnostics.data.logTail.length === 0 ? (
              <p className="hint">No log lines recorded yet.</p>
            ) : (
              <pre className="diagnostics-log">{diagnostics.data.logTail.join('\n')}</pre>
            )}
          </section>
        </>
      )}
    </main>
  )
}
