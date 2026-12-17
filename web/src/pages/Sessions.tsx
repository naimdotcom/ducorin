import { Archive, ChevronLeft, ChevronRight, Ellipsis, GitBranch, MessageSquarePlus, Pin, Plus, Search } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'wouter'
import { apiPut, errorMessage, useApi } from '../api'
import '../chat/chat.css'
import Sheet, { SheetOption } from '../chat/Sheet'
import DrawerButton from '../components/DrawerButton'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import { ListSkeleton } from '../components/Skeleton'
import { formatAgo } from '../format'
import { useAttention, useLiveChanges } from '../live'
import type { Project, SessionStatus, SessionSummary } from '../types'
import './projects.css'
import './sessions.css'

type FilterTab = 'all' | 'pinned' | 'archived'

function sessionDotClass(status: SessionStatus | undefined): string {
  if (status === 'needs_you') return 'session-dot session-dot-needs_you'
  if (status === 'working') return 'session-dot session-dot-working'
  return 'session-dot session-dot-idle'
}

function sessionSubtitle(session: SessionSummary, status: SessionStatus | undefined): string {
  const ago = formatAgo(session.lastActive)
  if (status === 'needs_you') return `${session.source} · waiting ${ago}`
  if (status === 'working') return `${session.source} · ${ago}`
  if (session.archived) return `Archived · ${ago} · ${session.source}`
  if (session.pinned) return `Pinned · ${ago}`
  return `${ago} · ${session.source}`
}

export default function Sessions({ projectId }: { projectId: string }) {
  const sessions = useApi<SessionSummary[]>(`/api/projects/${encodeURIComponent(projectId)}/sessions`)
  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(sessions.reload, (change) => change.project === projectId)
  const project = projects.data?.find((each) => each.id === projectId)
  const attention = useAttention()
  const [tab, setTab] = useState<FilterTab>('all')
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
  const visibleSessions =
    sessions.data?.filter((session) => {
      if (tab === 'pinned') return Boolean(session.pinned) && !session.archived
      if (tab === 'archived') return Boolean(session.archived)
      return !session.archived
    }) ?? []

  return (
    <main className="page sessions-page">
      <header className="page-header">
        <DrawerButton />
        <IconLink href="/" label="Projects">
          <ChevronLeft size={22} strokeWidth={1.8} aria-hidden="true" />
        </IconLink>
        <div className="sessions-header-title">
          <h1 className="truncate">{project?.name ?? 'Sessions'}</h1>
          {project?.path && <div className="sessions-header-sub">{project.path}</div>}
        </div>
        <IconLink href={`/p/${encodeURIComponent(projectId)}/changes`} label="Changes">
          <GitBranch size={20} strokeWidth={1.8} aria-hidden="true" />
        </IconLink>
        <button
          type="button"
          className="icon-button"
          onClick={() => setMenuOpen(true)}
          aria-label="Project menu"
          title="Project menu"
        >
          <Ellipsis size={20} strokeWidth={1.8} aria-hidden="true" />
        </button>
      </header>

      <div className="sessions-controls">
        <Link className="sessions-search-bar" href={`/p/${encodeURIComponent(projectId)}/search`}>
          <Search size={18} strokeWidth={1.8} aria-hidden="true" />
          <span className="truncate">Search in {project?.name ?? 'project'}</span>
        </Link>
        <div className="sessions-tabs" role="tablist" aria-label="Filter chats">
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'all'}
            className={`sessions-tab${tab === 'all' ? ' sessions-tab-active' : ''}`}
            onClick={() => setTab('all')}
          >
            All
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'pinned'}
            className={`sessions-tab${tab === 'pinned' ? ' sessions-tab-active' : ''}`}
            onClick={() => setTab('pinned')}
          >
            Pinned
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'archived'}
            className={`sessions-tab${tab === 'archived' ? ' sessions-tab-active' : ''}`}
            onClick={() => setTab('archived')}
          >
            Archived
          </button>
        </div>
      </div>

      {muteError && <p className="form-error">{muteError}</p>}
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
      {sessions.data && sessions.data.length > 0 && visibleSessions.length === 0 && (
        <EmptyState
          icon={tab === 'pinned' ? <Pin size={22} strokeWidth={1.75} /> : <Archive size={22} strokeWidth={1.75} />}
          description={
            tab === 'pinned'
              ? 'No pinned chats in this project.'
              : tab === 'archived'
                ? 'No archived chats in this project.'
                : 'All chats in this project are archived.'
          }
          action={
            tab === 'all' && archivedCount > 0 ? (
              <button type="button" className="secondary-button" onClick={() => setTab('archived')}>
                Show archived ({archivedCount})
              </button>
            ) : (
              <button type="button" className="secondary-button" onClick={() => setTab('all')}>
                Show all chats
              </button>
            )
          }
        />
      )}

      {visibleSessions.length > 0 && (
        <ul className="sessions-list">
          {visibleSessions.map((session) => {
            const status = attention.data?.sessions[`${projectId}/${session.id}`]
            return (
              <li key={session.id}>
                <Link
                  className={`session-row${status === 'needs_you' ? ' session-row-needs_you' : ''}`}
                  href={`/p/${encodeURIComponent(projectId)}/s/${encodeURIComponent(session.id)}`}
                >
                  <span className={sessionDotClass(status)} aria-hidden="true" />
                  <div className="session-row-main">
                    <div className="session-row-title">{session.title}</div>
                    <div className="session-row-meta">{sessionSubtitle(session, status)}</div>
                  </div>
                  <span className="session-row-side">
                    {status === 'needs_you' ? (
                      <span className="status-pill status-pill-needs_you">Needs you</span>
                    ) : status === 'working' ? (
                      <span className="status-pill status-pill-working">Working</span>
                    ) : session.pinned ? (
                      <Pin size={16} strokeWidth={1.8} className="session-pin-icon" aria-label="Pinned" />
                    ) : (
                      <ChevronRight size={18} strokeWidth={1.8} aria-hidden="true" />
                    )}
                  </span>
                </Link>
              </li>
            )
          })}
        </ul>
      )}

      <div className="sessions-fab-wrap">
        <Link className="sessions-fab" href={`/p/${encodeURIComponent(projectId)}/new`}>
          <Plus size={18} strokeWidth={2} aria-hidden="true" />
          New chat
        </Link>
      </div>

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
