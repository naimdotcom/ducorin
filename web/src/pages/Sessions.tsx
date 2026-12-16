import { Link } from 'wouter'
import { useApi } from '../api'
import StatusDot from '../components/StatusDot'
import { formatAgo } from '../format'
import { useAttention, useLiveChanges } from '../live'
import type { Project, SessionSummary } from '../types'

export default function Sessions({ projectId }: { projectId: string }) {
  const sessions = useApi<SessionSummary[]>(`/api/projects/${encodeURIComponent(projectId)}/sessions`)
  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(sessions.reload, (change) => change.project === projectId)
  const project = projects.data?.find((each) => each.id === projectId)
  const attention = useAttention()

  return (
    <main className="page">
      <Link className="link-button back-link" href="/">
        ← Projects
      </Link>
      <header className="page-header">
        <h1>{project?.name ?? 'Sessions'}</h1>
        <Link className="primary-button new-chat-button" href={`/p/${encodeURIComponent(projectId)}/new`}>
          + New chat
        </Link>
      </header>
      {project?.path && <p className="hint truncate page-subtitle">{project.path}</p>}
      {sessions.error && <p className="form-error">{sessions.error.message}</p>}
      <ul className="list">
        {sessions.data?.map((session) => (
          <li key={session.id}>
            <Link className="list-row" href={`/p/${encodeURIComponent(projectId)}/s/${encodeURIComponent(session.id)}`}>
              <div className="list-main">
                <strong className="clamp-2">
                  <StatusDot status={attention.data?.sessions[`${projectId}/${session.id}`]} />
                  {session.title}
                </strong>
              </div>
              <div className="list-side">
                <span>{formatAgo(session.lastActive)}</span>
                <span className="source-badge">{session.source}</span>
              </div>
            </Link>
          </li>
        ))}
      </ul>
    </main>
  )
}
