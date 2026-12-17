import { ChevronLeft, ShieldCheck } from 'lucide-react'
import { Link } from 'wouter'
import { useApi } from '../api'
import DrawerButton from '../components/DrawerButton'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import ReloadButton from '../components/ReloadButton'
import { HistorySkeleton } from '../components/Skeleton'
import { formatAgo, formatDate } from '../format'
import './history.css'

type ApprovalOutcome = 'allowed' | 'allowed_always' | 'denied' | 'withdrawn' | 'stopped'

type ApprovalHistoryEntry = {
  id: number
  projectId: string
  projectName: string
  sessionId: string
  toolName: string
  inputSummary: string
  outcome: ApprovalOutcome | string
  answeredBy: string
  askedAt: string
  answeredAt: string
}

const outcomeLabels: Record<string, string> = {
  allowed: 'Allowed',
  allowed_always: 'Allowed always',
  denied: 'Denied',
  withdrawn: 'Withdrawn',
  stopped: 'Stopped',
}

function outcomeClass(outcome: string): string {
  switch (outcome) {
    case 'allowed':
    case 'allowed_always':
      return 'history-outcome-allowed'
    case 'denied':
    case 'stopped':
      return 'history-outcome-denied'
    default:
      return 'history-outcome-withdrawn'
  }
}

function formatWaitTime(askedIso: string, answeredIso: string): string {
  const ms = Math.max(0, new Date(answeredIso).getTime() - new Date(askedIso).getTime())
  if (ms < 1000) return `${Math.round(ms)}ms`
  const seconds = Math.round(ms / 1000)
  if (seconds < 60) return `${seconds}s`
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) {
    const rem = seconds % 60
    return rem > 0 ? `${minutes}m ${rem}s` : `${minutes}m`
  }
  const hours = Math.floor(minutes / 60)
  const remMinutes = minutes % 60
  return remMinutes > 0 ? `${hours}h ${remMinutes}m` : `${hours}h`
}

export default function History() {
  const history = useApi<ApprovalHistoryEntry[]>('/api/history')

  return (
    <main className="page">
      <header className="page-header">
        <DrawerButton />
        <IconLink href="/settings" label="Settings">
          <ChevronLeft size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <h1>Approval history</h1>
        <ReloadButton />
      </header>

      {history.error && <p className="form-error">{history.error.message}</p>}
      {!history.data && !history.error && <HistorySkeleton />}
      {history.data?.length === 0 && (
        <EmptyState
          icon={<ShieldCheck size={22} strokeWidth={1.75} />}
          description="No permission requests have been recorded yet."
          action={
            <Link className="secondary-button" href="/">
              Browse projects
            </Link>
          }
        />
      )}

      {history.data && history.data.length > 0 && (
        <ul className="history-list">
          {history.data.map((entry) => (
            <li key={entry.id} className="card history-item">
              <div className="history-top">
                <strong className="history-tool">
                  {entry.toolName === 'AskUserQuestion' ? 'Question' : entry.toolName}
                </strong>
                <span className={`history-outcome ${outcomeClass(entry.outcome)}`}>
                  {outcomeLabels[entry.outcome] ?? entry.outcome}
                </span>
              </div>

              {entry.inputSummary && <p className="history-summary">{entry.inputSummary}</p>}

              <div className="history-meta">
                <Link
                  className="history-project truncate"
                  href={`/p/${encodeURIComponent(entry.projectId)}/s/${encodeURIComponent(entry.sessionId)}`}
                >
                  {entry.projectName || entry.projectId}
                </Link>
                {entry.answeredBy && <span>by {entry.answeredBy}</span>}
                <span>waited {formatWaitTime(entry.askedAt, entry.answeredAt)}</span>
                <span title={formatDate(entry.answeredAt)}>{formatAgo(entry.answeredAt)}</span>
              </div>
            </li>
          ))}
        </ul>
      )}
    </main>
  )
}
