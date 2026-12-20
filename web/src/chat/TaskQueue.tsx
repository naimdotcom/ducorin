import { Clock, X } from 'lucide-react'
import { useState } from 'react'
import { apiDelete, apiPost, errorMessage } from '../api'
import type { QueueState } from '../types'
import './taskQueue.css'

type Props = {
  projectId: string
  sessionId: string
  queue: QueueState | undefined
}

export default function TaskQueue({ projectId, sessionId, queue }: Props) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()

  if (!queue || queue.items.length === 0) return null

  const base = `/api/projects/${encodeURIComponent(projectId)}/sessions/${encodeURIComponent(sessionId)}/queue`

  const run = async (action: () => Promise<unknown>) => {
    if (busy) return
    setError(undefined)
    setBusy(true)
    try {
      await action()
    } catch (caught) {
      setError(errorMessage(caught))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className={`task-queue${queue.paused ? ' task-queue-paused' : ''}`} aria-label="Queued messages">
      {queue.paused && (
        <div className="task-queue-header">
          <div className="task-queue-heading">
            <span className="task-queue-title">Queue paused ({queue.items.length})</span>
            <span className="task-queue-memory">In-memory only</span>
          </div>
          <div className="task-queue-actions">
            <button
              type="button"
              className="btn btn-primary btn-sm"
              onClick={() => run(() => apiPost(`${base}/next`, {}))}
              disabled={busy}
            >
              Send next
            </button>
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              onClick={() => run(() => apiDelete(base))}
              disabled={busy}
            >
              Clear
            </button>
          </div>
        </div>
      )}
      {error && <p className="task-queue-error">{error}</p>}
      <ul className="task-queue-items">
        {queue.items.map((item) => {
          const imagesLabel = item.imageCount
            ? `${item.imageCount} ${item.imageCount === 1 ? 'picture' : 'pictures'}`
            : undefined
          const text = item.text.trim()
          const displayText = text !== '' ? `“${text}”` : imagesLabel
          return (
            <li className="task-queue-item" key={item.id}>
              <Clock size={14} strokeWidth={1.9} className="task-queue-item-icon" aria-hidden="true" />
              <div className="task-queue-item-body">
                <span className="task-queue-item-text">
                  <span className="task-queue-prefix">Queued:</span> {displayText}
                </span>
                {text !== '' && imagesLabel && <span className="task-queue-item-images">+{imagesLabel}</span>}
              </div>
              <button
                type="button"
                className="task-queue-remove"
                onClick={() => run(() => apiDelete(`${base}/${encodeURIComponent(item.id)}`))}
                disabled={busy}
                aria-label="Remove queued message"
                title="Remove"
              >
                <X size={15} strokeWidth={2} aria-hidden="true" />
              </button>
            </li>
          )
        })}
      </ul>
    </section>
  )
}
