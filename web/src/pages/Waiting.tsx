import { Check, ChevronRight } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'wouter'
import { useApi } from '../api'
import PermissionCard from '../components/PermissionCard'
import { ListSkeleton } from '../components/Skeleton'
import { useAttention } from '../live'
import type { PermissionRequest } from '../types'
import './waiting.css'

type ApprovalHistoryEntry = {
  id: number
  projectId: string
  projectName: string
  sessionId: string
  toolName: string
  inputSummary: string
  outcome: string
  answeredAt: string
}

type FilterKind = 'all' | 'commands' | 'questions'

function isQuestionRequest(request: PermissionRequest): boolean {
  return request.toolName === 'AskUserQuestion'
}

function isSameLocalDay(iso: string, now: Date): boolean {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return false
  return (
    date.getFullYear() === now.getFullYear() &&
    date.getMonth() === now.getMonth() &&
    date.getDate() === now.getDate()
  )
}

function countTodayEntries(entries: ApprovalHistoryEntry[]): number {
  const now = new Date()
  return entries.filter((entry) => isSameLocalDay(entry.answeredAt, now)).length
}

export default function Waiting() {
  const attention = useAttention()
  const history = useApi<ApprovalHistoryEntry[]>('/api/history')
  const [filter, setFilter] = useState<FilterKind>('all')

  const waiting = attention.data?.permissions ?? []
  const questionCount = waiting.filter(isQuestionRequest).length
  const commandCount = waiting.length - questionCount
  const filteredWaiting = waiting.filter((request) => {
    if (filter === 'questions') return isQuestionRequest(request)
    if (filter === 'commands') return !isQuestionRequest(request)
    return true
  })

  const historyEntries = history.data ?? []
  const todayCount = countTodayEntries(historyEntries)
  const historyLineLabel =
    todayCount > 0
      ? `Earlier today · ${todayCount} answered`
      : historyEntries.length > 0
        ? `Approval history · ${historyEntries.length} answered`
        : null

  return (
    <main className="page waiting-page">
      <header className="large-page-header waiting-header">
        <h1 className="large-title">Waiting</h1>
        {waiting.length > 0 && (
          <span className="waiting-pending-count">
            {waiting.length} pending
          </span>
        )}
      </header>

      {attention.error && <p className="form-error waiting-error">{attention.error.message}</p>}
      {attention.loading && !attention.data && (
        <div className="waiting-skeleton-wrap">
          <ListSkeleton count={3} />
        </div>
      )}

      {attention.data && waiting.length === 0 && (
        <section className="waiting-all-clear" aria-label="All clear">
          <div className="waiting-all-clear-icon" aria-hidden="true">
            <Check size={28} strokeWidth={2} />
          </div>
          <h2 className="waiting-all-clear-title">All clear</h2>
          <p className="waiting-all-clear-desc">
            No agent needs you. You&apos;ll get a push the moment one does.
          </p>
          <Link className="btn btn-secondary waiting-all-clear-btn" href="/history">
            View history
          </Link>
        </section>
      )}

      {waiting.length > 0 && (
        <>
          <div className="chips-row waiting-filters" role="tablist" aria-label="Filter waiting requests">
            <button
              type="button"
              role="tab"
              aria-selected={filter === 'all'}
              className={`chip${filter === 'all' ? ' is-active' : ''}`}
              onClick={() => setFilter('all')}
            >
              All {waiting.length}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={filter === 'commands'}
              className={`chip${filter === 'commands' ? ' is-active' : ''}`}
              onClick={() => setFilter('commands')}
            >
              Commands {commandCount}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={filter === 'questions'}
              className={`chip${filter === 'questions' ? ' is-active' : ''}`}
              onClick={() => setFilter('questions')}
            >
              Questions {questionCount}
            </button>
          </div>

          {filteredWaiting.length > 0 ? (
            <section className="waiting-list" aria-label="Pending approvals">
              {filteredWaiting.map((request) => (
                <PermissionCard key={request.id} request={request} variant="waiting" />
              ))}
            </section>
          ) : (
            <div className="waiting-filter-empty">
              <p className="hint">
                No {filter === 'commands' ? 'commands' : 'questions'} waiting right now.
              </p>
              <button
                type="button"
                className="btn btn-secondary btn-sm"
                onClick={() => setFilter('all')}
              >
                Show all {waiting.length}
              </button>
            </div>
          )}

          {historyLineLabel && (
            <div className="waiting-history-footer">
              <Link className="waiting-history-link" href="/history">
                <span>{historyLineLabel}</span>
                <ChevronRight size={14} strokeWidth={2} aria-hidden="true" />
              </Link>
            </div>
          )}
        </>
      )}
    </main>
  )
}
