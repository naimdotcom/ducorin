import { Bell } from 'lucide-react'
import { Link } from 'wouter'
import { useApi } from '../api'
import DrawerButton from '../components/DrawerButton'
import EmptyState from '../components/EmptyState'
import PermissionCard from '../components/PermissionCard'
import { ListSkeleton } from '../components/Skeleton'
import { formatAgo } from '../format'
import { useAttention } from '../live'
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

export default function Waiting() {
  const attention = useAttention()
  const history = useApi<ApprovalHistoryEntry[]>('/api/history')
  const waiting = attention.data?.permissions ?? []
  const recent = history.data?.slice(0, 5) ?? []

  return (
    <main className="page waiting-page">
      <header className="page-header">
        <DrawerButton />
        <h1>Waiting for you</h1>
      </header>

      {attention.error && <p className="form-error">{attention.error.message}</p>}
      {attention.loading && !attention.data && <ListSkeleton count={3} />}

      {attention.data && waiting.length === 0 && (
        <EmptyState
          icon={<Bell size={36} strokeWidth={1.5} />}
          description="Nothing waiting for you right now."
          action={
            <Link className="primary-button" href="/">
              Back to projects
            </Link>
          }
        />
      )}

      {waiting.length > 0 && (
        <section className="waiting-list" aria-label="Pending approvals">
          {waiting.map((request) => (
            <PermissionCard key={request.id} request={request} showSession />
          ))}
        </section>
      )}

      {recent.length > 0 && (
        <section className="waiting-history" aria-label="Earlier today">
          <div className="waiting-section-label">Earlier today</div>
          <div className="waiting-history-list">
            {recent.map((entry) => {
              const allowed = entry.outcome === 'allowed' || entry.outcome === 'allowed_always'
              const denied = entry.outcome === 'denied' || entry.outcome === 'stopped'
              const badgeLabel = allowed ? 'Allowed' : denied ? 'Denied' : entry.outcome
              return (
                <Link
                  key={entry.id}
                  className="waiting-history-row"
                  href={`/p/${encodeURIComponent(entry.projectId)}/s/${encodeURIComponent(entry.sessionId)}`}
                >
                  <span className="waiting-history-dot" aria-hidden="true" />
                  <div className="waiting-history-main">
                    <div className="waiting-history-title">{entry.inputSummary || entry.toolName}</div>
                    <div className="waiting-history-meta">
                      {entry.projectName} · {formatAgo(entry.answeredAt)}
                    </div>
                  </div>
                  <span
                    className={`waiting-history-badge${allowed ? ' is-allowed' : denied ? ' is-denied' : ''}`}
                  >
                    {badgeLabel}
                  </span>
                </Link>
              )
            })}
          </div>
        </section>
      )}
    </main>
  )
}
