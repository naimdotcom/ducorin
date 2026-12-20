import { Archive, ChevronLeft, ChevronRight, Ellipsis, GitBranch, MessageSquarePlus, Pin, Plus, Search } from 'lucide-react'
import { useState } from 'react'
import { Link, useLocation } from 'wouter'
import { apiPost, apiPut, errorMessage, useApi } from '../api'
import '../chat/chat.css'
import Sheet, { SheetOption } from '../chat/Sheet'
import { useAgentName } from '../chat/useAgent'
import AgentBadge from '../components/AgentBadge'
import DrawerButton from '../components/DrawerButton'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import { ListSkeleton } from '../components/Skeleton'
import { formatAgo } from '../format'
import { useAttention, useLiveChanges } from '../live'
import type { OutsideChat, Project, SessionStatus, SessionSummary } from '../types'
import './projects.css'
import './sessions.css'

type FilterTab = 'all' | 'pinned' | 'archived'

// A chat Tether has, or one that is only on the computer. Either may be newer there than here.
type Row = { kind: 'saved'; session: SessionSummary; newer?: OutsideChat } | { kind: 'outside'; chat: OutsideChat }

type Importing = { kind: 'idle' } | { kind: 'opening'; chat: string } | { kind: 'failed'; message: string }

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
  // Asking the agents takes a moment, so their chats arrive after Tether's own.
  const outside = useApi<OutsideChat[]>(`/api/projects/${encodeURIComponent(projectId)}/outside-chats`)
  const [importing, setImporting] = useState<Importing>({ kind: 'idle' })
  const [agentFilter, setAgentFilter] = useState<string>()
  const [, navigate] = useLocation()
  const agentName = useAgentName()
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
  const rows: Row[] = [
    ...(sessions.data ?? []).map((session): Row => ({ kind: 'saved', session, newer: outside.data?.find((chat) => chat.session === session.id) })),
    ...(outside.data ?? []).filter((chat) => !chat.session).map((chat): Row => ({ kind: 'outside', chat })),
  ]
  const rowAgent = (row: Row) => (row.kind === 'saved' ? row.session.agent : row.chat.agent)
  const rowTime = (row: Row) => new Date(row.kind === 'saved' ? row.session.lastActive : row.chat.updatedAt).getTime()
  const rowPinned = (row: Row) => (row.kind === 'saved' && row.session.pinned ? 1 : 0)
  const agentsHere = [...new Set(rows.map(rowAgent))]
  const filter = agentFilter && agentsHere.includes(agentFilter) ? agentFilter : undefined
  const visibleRows = rows
    .filter((row) => !filter || rowAgent(row) === filter)
    .filter((row) => {
      if (row.kind === 'outside') return tab === 'all'
      if (tab === 'pinned') return Boolean(row.session.pinned) && !row.session.archived
      if (tab === 'archived') return Boolean(row.session.archived)
      return !row.session.archived
    })
    .sort((a, b) => rowPinned(b) - rowPinned(a) || rowTime(b) - rowTime(a))

  const openFromComputer = async (chat: OutsideChat) => {
    setImporting({ kind: 'opening', chat: chat.id })
    try {
      const opened = await apiPost<{ sessionId: string }>(`/api/projects/${encodeURIComponent(projectId)}/outside-chats`, {
        agent: chat.agent,
        id: chat.id,
      })
      navigate(`/p/${encodeURIComponent(projectId)}/s/${encodeURIComponent(opened.sessionId)}`)
    } catch (caught) {
      setImporting({ kind: 'failed', message: errorMessage(caught) })
    }
  }

  const computerRow = (chat: OutsideChat, title: string, note: string) => (
    <li key={chat.session ?? `${chat.agent}/${chat.id}`}>
      <button type="button" className="session-row session-row-button" disabled={importing.kind === 'opening'} onClick={() => openFromComputer(chat)}>
        <span className={sessionDotClass(undefined)} aria-hidden="true" />
        <div className="session-row-main">
          <div className="session-row-title">{title}</div>
          <div className="session-row-meta">
            <AgentBadge agent={chat.agent} />
            {importing.kind === 'opening' && importing.chat === chat.id ? 'Copying to Tether…' : `${formatAgo(chat.updatedAt)} · ${note}`}
          </div>
        </div>
        <span className="session-row-side">
          <ChevronRight size={18} strokeWidth={1.8} aria-hidden="true" />
        </span>
      </button>
    </li>
  )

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

      {agentsHere.length > 1 && (
        <div className="sessions-agents" role="group" aria-label="Show chats from">
          {[undefined, ...agentsHere].map((each) => (
            <button
              key={each ?? 'all'}
              type="button"
              aria-pressed={filter === each}
              className={`sessions-tab${filter === each ? ' sessions-tab-active' : ''}`}
              onClick={() => setAgentFilter(each)}
            >
              {each ? agentName(each) : 'All agents'}
            </button>
          ))}
        </div>
      )}

      {muteError && <p className="form-error">{muteError}</p>}
      {importing.kind === 'failed' && <p className="form-error">{importing.message}</p>}
      {sessions.error && <p className="form-error">{sessions.error.message}</p>}
      {sessions.loading && !sessions.data && <ListSkeleton />}
      {sessions.data && rows.length === 0 && !outside.loading && (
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
      {sessions.data && rows.length > 0 && visibleRows.length === 0 && (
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

      {visibleRows.length > 0 && (
        <ul className="sessions-list">
          {visibleRows.map((row) => {
            if (row.kind === 'outside') return computerRow(row.chat, row.chat.title, 'On computer')
            const { session, newer } = row
            if (newer) return computerRow(newer, session.title, 'Changed on computer')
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
                    <div className="session-row-meta">
                      <AgentBadge agent={session.agent} />
                      {sessionSubtitle(session, status)}
                    </div>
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

      {outside.loading && !outside.data && <p className="hint">Looking for chats made on your computer…</p>}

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
