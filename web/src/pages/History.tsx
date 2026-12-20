import { ChevronLeft, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'wouter'
import { useApi } from '../api'
import AgentBadge from '../components/AgentBadge'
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
  agent?: string
  toolName: string
  inputSummary: string
  outcome: ApprovalOutcome | string
  answeredBy: string
  askedAt: string
  answeredAt: string
}

type FilterOutcome = 'all' | 'allowed' | 'denied' | 'withdrawn'

const outcomeLabels: Record<string, string> = {
  allowed: 'Allowed',
  allowed_always: 'Always allowed',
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

function matchesFilter(outcome: string, filter: FilterOutcome): boolean {
  if (filter === 'all') return true
  if (filter === 'allowed') return outcome === 'allowed' || outcome === 'allowed_always'
  if (filter === 'denied') return outcome === 'denied' || outcome === 'stopped'
  return outcome === 'withdrawn'
}

function entryHeadline(entry: ApprovalHistoryEntry): string {
  if (entry.inputSummary.trim()) return entry.inputSummary
  return entry.toolName === 'AskUserQuestion' ? 'Question' : entry.toolName
}

export default function History() {
  const history = useApi<ApprovalHistoryEntry[]>('/api/history')
  const [filter, setFilter] = useState<FilterOutcome>('all')

  const entries = history.data ?? []
  const filtered = entries.filter((entry) => matchesFilter(entry.outcome, filter))

  return (
    <main className="page history-page">
      <header className="page-header history-header">
        <IconLink href="/you" label="You">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <div className="history-header-text">
          <h1>Approval history</h1>
          <div className="history-header-sub">Every decision</div>
        </div>
        <ReloadButton />
      </header>

      <div className="chips-row history-filters" role="tablist" aria-label="Filter approvals">
        {(
          [
            ['all', 'All'],
            ['allowed', 'Allowed'],
            ['denied', 'Denied'],
            ['withdrawn', 'Withdrawn'],
          ] as [FilterOutcome, string][]
        ).map(([value, label]) => (
          <button
            key={value}
            type="button"
            role="tab"
            aria-selected={filter === value}
            className={`chip${filter === value ? ' is-active' : ''}`}
            onClick={() => setFilter(value)}
          >
            {label}
          </button>
        ))}
      </div>

      {history.error && <p className="form-error history-pad">{history.error.message}</p>}
      {!history.data && !history.error && (
        <div className="history-pad">
          <HistorySkeleton />
        </div>
      )}
      {history.data && filtered.length === 0 && (
        <div className="history-pad">
          <EmptyState
            icon={<ShieldCheck size={22} strokeWidth={1.75} />}
            description={
              entries.length === 0
                ? 'No permission requests have been recorded yet.'
                : 'No decisions match this filter.'
            }
            action={
              entries.length === 0 ? (
                <Link className="btn btn-secondary" href="/">
                  Browse projects
                </Link>
              ) : (
                <button type="button" className="btn btn-secondary" onClick={() => setFilter('all')}>
                  Show all
                </button>
              )
            }
          />
        </div>
      )}

      {filtered.length > 0 && (
        <ul className="ui-list">
          {filtered.map((entry) => (
            <li key={entry.id}>
              <Link
                className={`ui-row history-row${entry.agent ? '' : ' ui-row-flush'}`}
                href={`/p/${encodeURIComponent(entry.projectId)}/s/${encodeURIComponent(entry.sessionId)}`}
                title={entry.answeredBy ? `Answered by ${entry.answeredBy} · ${formatDate(entry.answeredAt)}` : formatDate(entry.answeredAt)}
              >
                {entry.agent && <AgentBadge agent={entry.agent} size={30} />}
                <div className="ui-row-main">
                  <div className="history-command truncate">{entryHeadline(entry)}</div>
                  <div className="ui-row-sub">
                    {entry.projectName || entry.projectId} · {formatAgo(entry.answeredAt)}
                  </div>
                </div>
                <span className={`history-outcome ${outcomeClass(entry.outcome)}`}>
                  {outcomeLabels[entry.outcome] ?? entry.outcome}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </main>
  )
}
