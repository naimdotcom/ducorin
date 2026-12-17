import { Archive, ChevronLeft, Ellipsis, GitBranch, MessageSquarePlus, Pin, Plus, Search } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'wouter'
import { apiPut, errorMessage, useApi } from '../api'
import '../chat/chat.css'
import Sheet, { SheetOption } from '../chat/Sheet'
import DrawerButton from '../components/DrawerButton'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import { ListSkeleton } from '../components/Skeleton'
import StatusDot from '../components/StatusDot'
import { formatAgo } from '../format'
import { useAttention, useLiveChanges } from '../live'
import type { Project, SessionSummary } from '../types'
import './sessions.css'

export default function Sessions({ projectId }: { projectId: string }) {
  const sessions = useApi<SessionSummary[]>(`/api/projects/${encodeURIComponent(projectId)}/sessions`)
  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(sessions.reload, (change) => change.project === projectId)
  const project = projects.data?.find((each) => each.id === projectId)
  const attention = useAttention()
  const [showArchived, setShowArchived] = useState(false)
  const [menuOpen, setMenuOpen] = useState(false)
  const [muteError, setMuteError] = useState<string>()
  const [muteBusy, setMuteBusy] = useState(false)
  const muted = project?.muted ?? false

  const toggleMute = async () => {
    setMuteBusy(true)
    setMuteError(undefined)
    try {
      await apiPut(`/api/projects/${encodeURIComponent(projectId)}/mute`, { muted: !muted })
      projects.reload()
    } catch (caught) {
      setMuteError(errorMessage(caught))
    } finally {
      setMuteBusy(false)
    }
  }

  const archivedCount = sessions.data?.filter((session) => session.archived).length ?? 0
  const visibleSessions = sessions.data?.filter((session) => showArchived || !session.archived) ?? []

  return (
    <main className="page">
      <header className="page-header sessions-header">
        <DrawerButton />
        <IconLink href="/" label="Projects">
          <ChevronLeft size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <h1 className="truncate">{project?.name ?? 'Sessions'}</h1>
        <IconLink href={`/p/${encodeURIComponent(projectId)}/search`} label="Search project">
          <Search size={18} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <IconLink href={`/p/${encodeURIComponent(projectId)}/changes`} label="Changes">
          <GitBranch size={18} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <Link className="primary-button new-chat-button" aria-label="New chat" href={`/p/${encodeURIComponent(projectId)}/new`}>
          <Plus size={16} strokeWidth={2} aria-hidden="true" />
          <span className="new-chat-label">New chat</span>
        </Link>
        <button
          type="button"
          className="icon-button"
          onClick={() => setMenuOpen(true)}
          aria-label="Project menu"
          title="Project menu"
        >
          <Ellipsis size={20} strokeWidth={1.75} aria-hidden="true" />
        </button>
      </header>
      {project?.path && <p className="hint truncate page-subtitle">{project.path}</p>}
      {muteError && <p className="form-error">{muteError}</p>}
      {archivedCount > 0 && (
        <div className="sessions-toolbar">
          <button
            type="button"
            className="archive-toggle"
            onClick={() => setShowArchived((value) => !value)}
            aria-pressed={showArchived}
          >
            {showArchived ? `Hide archived (${archivedCount})` : `Show archived (${archivedCount})`}
          </button>
        </div>
      )}
      {sessions.error && <p className="form-error">{sessions.error.message}</p>}
      {sessions.loading && !sessions.data && <ListSkeleton />}
      {sessions.data && sessions.data.length === 0 && (
        <EmptyState
          icon={<MessageSquarePlus size={22} strokeWidth={1.75} />}
          description="No chats in this project yet."
          action={
            <Link className="primary-button" href={`/p/${encodeURIComponent(projectId)}/new`}>
              Start a new chat
            </Link>
          }
        />
      )}
      {sessions.data && sessions.data.length > 0 && visibleSessions.length === 0 && archivedCount > 0 && (
        <EmptyState
          icon={<Archive size={22} strokeWidth={1.75} />}
          description="All chats in this project are archived."
          action={
            <button type="button" className="secondary-button" onClick={() => setShowArchived(true)}>
              Show archived ({archivedCount})
            </button>
          }
        />
      )}
      <ul className="list">
        {visibleSessions.map((session) => (
          <li key={session.id}>
            <Link className="list-row" href={`/p/${encodeURIComponent(projectId)}/s/${encodeURIComponent(session.id)}`}>
              <div className="list-main">
                <strong className="clamp-2 session-title-row">
                  <StatusDot status={attention.data?.sessions[`${projectId}/${session.id}`]} />
                  {session.pinned && <Pin size={14} strokeWidth={2} className="session-pin-icon" aria-label="Pinned" />}
                  {session.title}
                </strong>
              </div>
              <div className="list-side">
                <span>{formatAgo(session.lastActive)}</span>
                <div className="session-badges">
                  {session.archived && <span className="source-badge">Archived</span>}
                  <span className="source-badge">{session.source}</span>
                </div>
              </div>
            </Link>
          </li>
        ))}
      </ul>
      {menuOpen && (
        <Sheet title={project?.name ?? 'Project'} onClose={() => setMenuOpen(false)}>
          <SheetOption
            label={muted ? 'Unmute notifications' : 'Mute notifications'}
            description={muted ? 'Receive notifications for chats in this project.' : 'Silence notifications for chats in this project.'}
            disabled={muteBusy}
            onClick={() => {
              setMenuOpen(false)
              toggleMute()
            }}
          />
          <SheetOption
            label="Reload page"
            description="Refresh the session list and connection."
            onClick={() => window.location.reload()}
          />
        </Sheet>
      )}
    </main>
  )
}
