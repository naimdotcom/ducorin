import { ChevronLeft, Plus } from 'lucide-react'
import { Link } from 'wouter'
import { useApi } from '../api'
import IconLink from '../components/IconLink'
import ReloadButton from '../components/ReloadButton'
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
      <header className="page-header">
        <IconLink href="/" label="Projects">
          <ChevronLeft size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <h1 className="truncate">{project?.name ?? 'Sessions'}</h1>
        <ReloadButton />
        <Link className="primary-button new-chat-button" href={`/p/${encodeURIComponent(projectId)}/new`}>
          <Plus size={16} strokeWidth={2} aria-hidden="true" />
          New chat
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
