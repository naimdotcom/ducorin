import {
  Archive,
  ChevronLeft,
  ChevronRight,
  Ellipsis,
  GitBranch,
  MessageSquarePlus,
  MonitorSmartphone,
  Pin,
  Plus,
  Search,
} from 'lucide-react'
import { useState } from 'react'
import { Link, useLocation } from 'wouter'
import { useAgentFilter } from '../agentFilterContext'
import { apiPost, apiPut, errorMessage, useApi } from '../api'
import '../chat/chat.css'
import Sheet, { SheetOption } from '../chat/Sheet'
import AgentBadge from '../components/AgentBadge'
import AgentFilterChips from '../components/AgentFilterChips'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import OfflineBanner from '../components/OfflineBanner'
import { ListSkeleton } from '../components/Skeleton'
import StatusDot from '../components/StatusDot'
import { formatAgo } from '../format'
import { useAttention, useLiveChanges } from '../live'
import { sessionNeedsYouCount, workingAgentIds } from '../status'
import type {
  GitStatus,
  OutsideChat,
  PermissionRequest,
  Project,
  SessionStatus,
  SessionSummary,
} from '../types'
import './sessions.css'

type FilterTab = 'all' | 'pinned' | 'archived'

type Row =
  | { kind: 'saved'; session: SessionSummary; newer?: OutsideChat }
  | { kind: 'outside'; chat: OutsideChat }

type Importing =
  | { kind: 'idle' }
  | { kind: 'opening'; chat: string }
  | { kind: 'failed'; message: string }

function sessionSubtitle(
  session: SessionSummary,
  status: SessionStatus | undefined,
  permissions: PermissionRequest[] | undefined,
  projectId: string,
): string {
  const ago = formatAgo(session.lastActive)
  if (status === 'needs_you') {
    const request = permissions?.find(
      (item) => item.project === projectId && item.session === session.id,
    )
    if (request?.toolName === 'AskUserQuestion') {
      const count = sessionNeedsYouCount(permissions, projectId, session.id)
      return `Asks ${count} ${count === 1 ? 'question' : 'questions'} · ${ago}`
    }
    if (request?.toolName === 'Bash') return `Wants to run a command · ${ago}`
    return `Needs you · ${ago}`
  }
  if (status === 'working') return `${ago} · ${session.source}`
  if (session.archived) return `Archived · ${ago} · ${session.source}`
  if (session.pinned) return `Pinned · ${ago}`
  return `${ago} · ${session.source}`
}

export default function Sessions({ projectId }: { projectId: string }) {
  const encodedProject = encodeURIComponent(projectId)
  const sessions = useApi<SessionSummary[]>(`/api/projects/${encodedProject}/sessions`)
  const projects = useApi<Project[]>('/api/projects')
  const gitStatus = useApi<GitStatus>(`/api/projects/${encodedProject}/git/status`)
  useLiveChanges(sessions.reload, (change) => change.project === projectId)
  const project = projects.data?.find((each) => each.id === projectId)
  const attention = useAttention()
  const [tab, setTab] = useState<FilterTab>('all')
  const [menuOpen, setMenuOpen] = useState(false)
  const [muteError, setMuteError] = useState<string>()
  const [muteBusy, setMuteBusy] = useState(false)
  const outside = useApi<OutsideChat[]>(`/api/projects/${encodedProject}/outside-chats`)
  const [importing, setImporting] = useState<Importing>({ kind: 'idle' })
  const [agentFilter] = useAgentFilter()
  const [, navigate] = useLocation()
  const muted = project?.muted ?? false
  const isOffline = Boolean(sessions.error)

  const toggleMute = async () => {
    setMuteBusy(true)
    setMuteError(undefined)
    try {
      await apiPut(`/api/projects/${encodedProject}/mute`, { muted: !muted })
      projects.reload()
    } catch (caught) {
      setMuteError(errorMessage(caught))
    } finally {
      setMuteBusy(false)
    }
  }

  const primaryRepo = gitStatus.data?.repos[0]
  const changedCount = gitStatus.data?.repos.reduce((sum, repo) => sum + repo.files.length, 0) ?? 0
  const branchLabel = primaryRepo?.branch
    ? changedCount > 0
      ? `${primaryRepo.branch} · ${changedCount}`
      : primaryRepo.branch
    : 'Changes'

  const archivedCount = sessions.data?.filter((session) => session.archived).length ?? 0
  const rows: Row[] = [
    ...(sessions.data ?? []).map(
      (session): Row => ({
        kind: 'saved',
        session,
        newer: outside.data?.find((chat) => chat.session === session.id),
      }),
    ),
    ...(outside.data ?? [])
      .filter((chat) => !chat.session)
      .map((chat): Row => ({ kind: 'outside', chat })),
  ]
  const rowAgent = (row: Row) => (row.kind === 'saved' ? row.session.agent : row.chat.agent)
  const rowTime = (row: Row) =>
    new Date(row.kind === 'saved' ? row.session.lastActive : row.chat.updatedAt).getTime()
  const rowPinned = (row: Row) => (row.kind === 'saved' && row.session.pinned ? 1 : 0)
  const rowRank = (row: Row) => {
    if (row.kind !== 'saved') return 2
    const status = attention.data?.sessions[`${projectId}/${row.session.id}`]
    if (status === 'needs_you') return 0
    if (status === 'working') return 1
    return 2
  }
  const workingIds = workingAgentIds(attention.data)
  const visibleRows = rows
    .filter((row) => !agentFilter || rowAgent(row) === agentFilter)
    .filter((row) => {
      if (row.kind === 'outside') return tab === 'all'
      if (tab === 'pinned') return Boolean(row.session.pinned) && !row.session.archived
      if (tab === 'archived') return Boolean(row.session.archived)
      return !row.session.archived
    })
    .sort((a, b) => rowRank(a) - rowRank(b) || rowPinned(b) - rowPinned(a) || rowTime(b) - rowTime(a))

  const openFromComputer = async (chat: OutsideChat) => {
    setImporting({ kind: 'opening', chat: chat.id })
    try {
      const opened = await apiPost<{ sessionId: string }>(
        `/api/projects/${encodedProject}/outside-chats`,
        { agent: chat.agent, id: chat.id },
      )
      navigate(`/p/${encodedProject}/s/${encodeURIComponent(opened.sessionId)}`)
    } catch (caught) {
      setImporting({ kind: 'failed', message: errorMessage(caught) })
    }
  }

  const computerRow = (chat: OutsideChat, title: string, note: string) => (
    <li key={chat.session ?? `${chat.agent}/${chat.id}`}>
      <button
        type="button"
        className="ui-row"
        disabled={importing.kind === 'opening'}
        onClick={() => openFromComputer(chat)}
      >
        <AgentBadge agent={chat.agent} size={30} />
        <div className="ui-row-main">
          <div className="ui-row-title">{title}</div>
          <div className="ui-row-sub">
            {importing.kind === 'opening' && importing.chat === chat.id
              ? 'Copying to Ducorin…'
              : `${formatAgo(chat.updatedAt)} · ${note}`}
          </div>
        </div>
        <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
      </button>
    </li>
  )

  return (
    <main className="page sessions-page">
      <header className="page-header sessions-header">
        <IconLink href="/" label="Home">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <div className="sessions-header-title">
          <h1 className="truncate">{project?.name ?? 'Chats'}</h1>
          {project?.path && <div className="sessions-header-sub">{project.path}</div>}
        </div>
        <IconLink href={`/p/${encodedProject}/preview`} label="Preview">
          <MonitorSmartphone size={20} strokeWidth={1.85} aria-hidden="true" />
        </IconLink>
        <Link
          className="icon-button sessions-branch-button"
          href={`/p/${encodedProject}/changes`}
          aria-label={`Changes on ${branchLabel}`}
          title={`Changes on ${branchLabel}`}
        >
          <GitBranch size={20} strokeWidth={1.85} aria-hidden="true" />
          {changedCount > 0 && (
            <span className="sessions-branch-badge" aria-hidden="true">
              {changedCount > 99 ? '99+' : changedCount}
            </span>
          )}
        </Link>
        <button
          type="button"
          className="icon-button sessions-menu-btn"
          onClick={() => setMenuOpen(true)}
          aria-label="Project menu"
          title="Project menu"
        >
          <Ellipsis size={20} strokeWidth={1.85} aria-hidden="true" />
        </button>
      </header>

      {isOffline && (
        <div className="sessions-offline-banner">
          <OfflineBanner />
        </div>
      )}

      <div className="sessions-controls">
        <Link className="search-field" href={`/p/${encodedProject}/search`}>
          <Search size={17} strokeWidth={1.85} aria-hidden="true" />
          <span className="truncate">Search in {project?.name ?? 'project'}</span>
        </Link>

        <div className="segmented" role="tablist" aria-label="Filter chats">
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'all'}
            className={`segmented-item${tab === 'all' ? ' is-active' : ''}`}
            onClick={() => setTab('all')}
          >
            All
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'pinned'}
            className={`segmented-item${tab === 'pinned' ? ' is-active' : ''}`}
            onClick={() => setTab('pinned')}
          >
            Pinned
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'archived'}
            className={`segmented-item${tab === 'archived' ? ' is-active' : ''}`}
            onClick={() => setTab('archived')}
          >
            Archived
          </button>
        </div>

        <AgentFilterChips allLabel="All agents" workingIds={workingIds} />
      </div>

      {muteError && <p className="form-error">{muteError}</p>}
      {importing.kind === 'failed' && <p className="form-error">{importing.message}</p>}
      {sessions.loading && !sessions.data && <ListSkeleton count={6} />}

      {sessions.data && rows.length === 0 && !outside.loading && !isOffline && (
        <EmptyState
          icon={<MessageSquarePlus size={22} strokeWidth={1.75} />}
          description="No chats in this project yet."
          action={
            <Link className="btn btn-primary" href={`/p/${encodedProject}/new`}>
              Start a new chat
            </Link>
          }
        />
      )}

      {sessions.data && rows.length > 0 && visibleRows.length === 0 && !isOffline && (
        <EmptyState
          icon={tab === 'pinned' ? <Pin size={22} strokeWidth={1.75} /> : <Archive size={22} strokeWidth={1.75} />}
          description={
            agentFilter
              ? 'No chats match the selected agent.'
              : tab === 'pinned'
                ? 'No pinned chats in this project.'
                : tab === 'archived'
                  ? 'No archived chats in this project.'
                  : 'All chats in this project are archived.'
          }
          action={
            tab === 'all' && archivedCount > 0 && !agentFilter ? (
              <button type="button" className="btn btn-secondary" onClick={() => setTab('archived')}>
                Show archived ({archivedCount})
              </button>
            ) : (
              <button type="button" className="btn btn-secondary" onClick={() => setTab('all')}>
                Show all chats
              </button>
            )
          }
        />
      )}

      {visibleRows.length > 0 && (
        <ul className={`ui-list sessions-list${isOffline ? ' sessions-list-offline' : ''}`}>
          {visibleRows.map((row) => {
            if (row.kind === 'outside') return computerRow(row.chat, row.chat.title, 'On computer')
            const { session, newer } = row
            if (newer) return computerRow(newer, session.title, 'Changed on computer')
            const status = attention.data?.sessions[`${projectId}/${session.id}`]
            const needsCount = sessionNeedsYouCount(attention.data?.permissions, projectId, session.id)
            const rowClass = ['ui-row', status === 'needs_you' ? 'ui-row-hot' : ''].filter(Boolean).join(' ')

            return (
              <li key={session.id}>
                <Link
                  className={rowClass}
                  href={`/p/${encodedProject}/s/${encodeURIComponent(session.id)}`}
                >
                  <AgentBadge agent={session.agent} size={30} />
                  <div className="ui-row-main">
                    <div className="ui-row-title">{session.title}</div>
                    <div className="ui-row-sub">
                      {sessionSubtitle(session, status, attention.data?.permissions, projectId)}
                    </div>
                  </div>
                  <span className="ui-row-side">
                    {status === 'needs_you' ? (
                      <span className="count-badge">{needsCount > 0 ? needsCount : '!'}</span>
                    ) : (
                      <StatusDot status={status} showIdle />
                    )}
                  </span>
                </Link>
              </li>
            )
          })}
        </ul>
      )}

      {outside.loading && !outside.data && (
        <p className="hint sessions-outside-hint">Looking for chats made on your computer…</p>
      )}

      {!isOffline ? (
        <div className="sessions-fab-wrap">
          <Link className="btn btn-primary sessions-fab" href={`/p/${encodedProject}/new`}>
            <Plus size={18} strokeWidth={2.2} aria-hidden="true" />
            <span>New chat</span>
          </Link>
        </div>
      ) : (
        <div className="sessions-offline-footer">
          <Link className="btn btn-secondary btn-block" href="/diagnostics">
            Open diagnostics
          </Link>
        </div>
      )}

      {menuOpen && (
        <Sheet title={project?.name ?? 'Project'} onClose={() => setMenuOpen(false)}>
          <SheetOption
            label="Schedules"
            description="Run an agent here on a timetable."
            onClick={() => {
              setMenuOpen(false)
              navigate(`/p/${encodedProject}/schedules`)
            }}
          />
          <SheetOption
            label={muted ? 'Unmute notifications' : 'Mute notifications'}
            description={
              muted
                ? 'Receive notifications for chats in this project.'
                : 'Silence notifications for chats in this project.'
            }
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
