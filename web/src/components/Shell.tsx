import {
  BarChart3,
  Bell,
  BellOff,
  ChevronDown,
  ChevronRight,
  Clock,
  FolderOpen,
  GitBranch,
  MoreHorizontal,
  Pin,
  Plus,
  Search,
  SlidersHorizontal,
  Wifi,
  X,
} from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { Link, useLocation } from 'wouter'
import { useApi } from '../api'
import { formatAgo } from '../format'
import { useAttention, useLiveChanges } from '../live'
import { projectStatus } from '../status'
import type { Project, SessionStatus, SessionSummary, UsageReport } from '../types'
import AppMark from './AppMark'
import AgentBadge from './AgentBadge'
import { DrawerContext } from './drawerContext'
import './drawer.css'
import './shell.css'

const desktopQuery = '(min-width: 1024px)'
const maxGroupChats = 8

function useIsDesktop(): boolean {
  const [matches, setMatches] = useState(() => window.matchMedia(desktopQuery).matches)
  useEffect(() => {
    const query = window.matchMedia(desktopQuery)
    const onChange = () => setMatches(query.matches)
    query.addEventListener('change', onChange)
    return () => query.removeEventListener('change', onChange)
  }, [])
  return matches
}

function parseRoute(location: string): { projectId?: string; sessionId?: string; isChat: boolean } {
  const sessionMatch = /^\/p\/([^/]+)\/s\/([^/]+)/.exec(location)
  if (sessionMatch) {
    return {
      projectId: decodeURIComponent(sessionMatch[1]),
      sessionId: decodeURIComponent(sessionMatch[2]),
      isChat: true,
    }
  }
  const newChatMatch = /^\/p\/([^/]+)\/new/.exec(location)
  if (newChatMatch) {
    return {
      projectId: decodeURIComponent(newChatMatch[1]),
      isChat: true,
    }
  }
  const projectMatch = /^\/p\/([^/]+)/.exec(location)
  if (projectMatch) {
    return {
      projectId: decodeURIComponent(projectMatch[1]),
      isChat: false,
    }
  }
  return { isChat: false }
}

function NavStatusDot({ status }: { status?: SessionStatus }) {
  if (status === 'needs_you') return <span className="nav-dot nav-dot-needs-you" aria-hidden="true" />
  if (status === 'working') return <span className="nav-dot nav-dot-working" aria-hidden="true" />
  return <span className="nav-dot nav-dot-idle" aria-hidden="true" />
}

export default function Shell({ children }: { children: ReactNode }) {
  const isDesktop = useIsDesktop()
  const [location] = useLocation()
  const { projectId, sessionId, isChat } = parseRoute(location)
  const [drawer, setDrawer] = useState<'unopened' | 'closed' | string>('unopened')
  const triggerRef = useRef<HTMLElement | null>(null)
  const prevOpenRef = useRef(false)
  const prevLocationRef = useRef(location)

  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(projects.reload)
  const attention = useAttention()
  const waitingCount = attention.data?.permissions.length ?? 0

  // Leaving the page closes the drawer for good, so going back to that page does not reopen it.
  if (drawer !== 'unopened' && drawer !== 'closed' && drawer !== location) setDrawer('closed')
  const isOpen = !isDesktop && drawer === location

  const openDrawer = useCallback(
    (trigger?: HTMLElement | null) => {
      triggerRef.current = trigger ?? (document.activeElement instanceof HTMLElement ? document.activeElement : null)
      setDrawer(location)
    },
    [location],
  )

  const closeDrawer = useCallback(() => {
    setDrawer('closed')
  }, [])

  useEffect(() => {
    const wasOpen = prevOpenRef.current
    const prevLocation = prevLocationRef.current
    prevOpenRef.current = isOpen
    prevLocationRef.current = location

    if (wasOpen && !isOpen && prevLocation === location && triggerRef.current?.isConnected) {
      triggerRef.current.focus({ preventScroll: true })
    }
  }, [isOpen, location])

  const contextValue = useMemo(() => (isDesktop ? null : { open: openDrawer }), [isDesktop, openDrawer])
  const changesProjectId = projectId ?? projects.data?.[0]?.id
  const changesHref = changesProjectId ? `/p/${encodeURIComponent(changesProjectId)}/changes` : '/'
  const activeProject = projectId ? projects.data?.find((p) => p.id === projectId) : undefined

  return (
    <DrawerContext.Provider value={contextValue}>
      {isDesktop ? (
        <div className="app-shell">
          <aside className="app-sidebar" aria-label="Workspace navigation">
            <WorkspaceNav
              projects={projects.data}
              waitingCount={waitingCount}
              changesHref={changesHref}
              attentionSessions={attention.data?.sessions}
            />
          </aside>
          {projectId && (
            <DesktopProjectPanel
              projectId={projectId}
              projectName={activeProject?.name ?? projectId}
              currentSessionId={sessionId}
              attentionSessions={attention.data?.sessions}
            />
          )}
          <div className="app-content">{children}</div>
        </div>
      ) : (
        <div className="mobile-shell">
          <div className="mobile-content">{children}</div>
          {!isChat && (
            <BottomTabBar
              location={location}
              waitingCount={waitingCount}
              changesHref={changesHref}
              onOpenMore={(button) => openDrawer(button)}
            />
          )}
          {drawer !== 'unopened' && (
            <MobileDrawer
              isOpen={isOpen}
              onClose={closeDrawer}
              projects={projects.data}
              waitingCount={waitingCount}
              changesHref={changesHref}
              attentionSessions={attention.data?.sessions}
            />
          )}
        </div>
      )}
    </DrawerContext.Provider>
  )
}

function BottomTabBar({
  location,
  waitingCount,
  changesHref,
  onOpenMore,
}: {
  location: string
  waitingCount: number
  changesHref: string
  onOpenMore: (button: HTMLButtonElement) => void
}) {
  const isWaiting = location === '/waiting'
  const isChanges = location.endsWith('/changes')
  const isUsage = location === '/usage'
  const isProjects = location === '/' || (location.startsWith('/p/') && !isChanges)

  return (
    <nav className="bottom-tab-bar" aria-label="Primary navigation">
      <Link className={`bottom-tab${isProjects ? ' is-active' : ''}`} href="/">
        <span className="bottom-tab-pill">
          <FolderOpen size={22} strokeWidth={1.8} aria-hidden="true" />
        </span>
        <span>Projects</span>
      </Link>
      <Link className={`bottom-tab${isWaiting ? ' is-active' : ''}`} href="/waiting">
        <span className="bottom-tab-pill">
          <Bell size={22} strokeWidth={1.8} aria-hidden="true" />
          {waitingCount > 0 && <span className="bottom-tab-badge">{waitingCount}</span>}
        </span>
        <span>Waiting</span>
      </Link>
      <Link className={`bottom-tab${isChanges ? ' is-active' : ''}`} href={changesHref}>
        <span className="bottom-tab-pill">
          <GitBranch size={22} strokeWidth={1.8} aria-hidden="true" />
        </span>
        <span>Changes</span>
      </Link>
      <Link className={`bottom-tab${isUsage ? ' is-active' : ''}`} href="/usage">
        <span className="bottom-tab-pill">
          <BarChart3 size={22} strokeWidth={1.8} aria-hidden="true" />
        </span>
        <span>Usage</span>
      </Link>
      <button
        type="button"
        className="bottom-tab"
        onClick={(event) => onOpenMore(event.currentTarget)}
        aria-label="More"
      >
        <span className="bottom-tab-pill">
          <MoreHorizontal size={22} strokeWidth={1.8} aria-hidden="true" />
        </span>
        <span>More</span>
      </button>
    </nav>
  )
}

function DesktopProjectPanel({
  projectId,
  projectName,
  currentSessionId,
  attentionSessions,
}: {
  projectId: string
  projectName: string
  currentSessionId?: string
  attentionSessions?: Record<string, SessionStatus>
}) {
  const encodedProject = encodeURIComponent(projectId)
  const sessions = useApi<SessionSummary[]>(`/api/projects/${encodedProject}/sessions`)
  useLiveChanges(sessions.reload, (change) => change.project === projectId)
  const visibleSessions = sessions.data?.filter((session) => !session.archived) ?? []

  return (
    <section className="desktop-sessions-panel" aria-label={`${projectName} chats`}>
      <div className="desktop-sessions-header">
        <span className="truncate">{projectName}</span>
        <Link
          className="sidebar-icon-action"
          href={`/p/${encodedProject}/new`}
          aria-label={`New chat in ${projectName}`}
          title="New chat"
        >
          <Plus size={18} strokeWidth={2} aria-hidden="true" />
        </Link>
      </div>
      <div className="desktop-sessions-list">
        {visibleSessions.map((session) => {
          const status = attentionSessions?.[`${projectId}/${session.id}`]
          const active = session.id === currentSessionId
          const meta =
            status === 'needs_you'
              ? 'Waiting for you'
              : status === 'working'
                ? 'Working'
                : session.pinned
                  ? 'Pinned'
                  : formatAgo(session.lastActive)
          return (
            <Link
              key={session.id}
              className={`desktop-session-row${active ? ' is-active' : ''}${status === 'needs_you' ? ' is-needs-you' : ''}`}
              href={`/p/${encodedProject}/s/${encodeURIComponent(session.id)}`}
              aria-current={active ? 'page' : undefined}
            >
              <NavStatusDot status={status} />
              <div className="desktop-session-main">
                <div className="desktop-session-title">{session.title}</div>
                <div className="desktop-session-meta">
                  <AgentBadge agent={session.agent} />
                  {meta}
                </div>
              </div>
              {status === 'needs_you' ? (
                <span className="desktop-session-pill is-needs-you">Needs you</span>
              ) : status === 'working' ? (
                <span className="desktop-session-pill is-working">Working</span>
              ) : (
                <ChevronRight size={18} strokeWidth={1.8} className="desktop-session-chevron" aria-hidden="true" />
              )}
            </Link>
          )
        })}
        {visibleSessions.length === 0 && sessions.data && (
          <p className="sidebar-empty-hint">No active chats.</p>
        )}
      </div>
    </section>
  )
}

function MobileDrawer({
  isOpen,
  onClose,
  projects,
  waitingCount,
  changesHref,
  attentionSessions,
}: {
  isOpen: boolean
  onClose: () => void
  projects?: Project[]
  waitingCount: number
  changesHref: string
  attentionSessions?: Record<string, SessionStatus>
}) {
  const closeButtonRef = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    if (!isOpen) return
    const prevOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    closeButtonRef.current?.focus({ preventScroll: true })

    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    document.addEventListener('keydown', onKey)
    return () => {
      document.body.style.overflow = prevOverflow
      document.removeEventListener('keydown', onKey)
    }
  }, [isOpen, onClose])

  return createPortal(
    <>
      <div className={`drawer-backdrop${isOpen ? ' is-open' : ''}`} onClick={onClose} aria-hidden="true" />
      <aside
        className={`drawer-panel${isOpen ? ' is-open' : ''}`}
        role="dialog"
        aria-modal="true"
        aria-label="Workspace navigation"
        aria-hidden={!isOpen || undefined}
        inert={!isOpen || undefined}
        // A link to the page already open changes no route, so it has to close the drawer itself.
        onClick={(event) => {
          if ((event.target as Element).closest('a')) onClose()
        }}
      >
        <WorkspaceNav
          onClose={onClose}
          closeButtonRef={closeButtonRef}
          projects={projects}
          waitingCount={waitingCount}
          changesHref={changesHref}
          attentionSessions={attentionSessions}
        />
      </aside>
    </>,
    document.body,
  )
}

function DrawerUsageMeter() {
  const usage = useApi<UsageReport>('/api/usage')
  useLiveChanges(usage.reload)
  const limits = usage.data?.planLimits
  if (!limits?.rate_limits_available) return null
  const fiveHour = limits.rate_limits.five_hour
  const sevenDay = limits.rate_limits.seven_day
  if (!fiveHour && !sevenDay) return null

  return (
    <Link href="/usage" className="sidebar-usage" aria-label="Usage limits">
      {fiveHour && (
        <div className="sidebar-usage-block">
          <div className="sidebar-usage-row">
            <span>5-hour limit</span>
            <span>{Math.round(fiveHour.utilization)}%</span>
          </div>
          <div className="sidebar-usage-track">
            <div
              className="sidebar-usage-fill"
              style={{ width: `${Math.min(100, Math.max(0, fiveHour.utilization))}%` }}
            />
          </div>
        </div>
      )}
      {sevenDay && (
        <div className="sidebar-usage-block">
          <div className="sidebar-usage-row">
            <span>Weekly</span>
            <span>{Math.round(sevenDay.utilization)}%</span>
          </div>
          <div className="sidebar-usage-track">
            <div
              className="sidebar-usage-fill"
              style={{ width: `${Math.min(100, Math.max(0, sevenDay.utilization))}%` }}
            />
          </div>
        </div>
      )}
    </Link>
  )
}

function WorkspaceNav({
  onClose,
  closeButtonRef,
  projects,
  waitingCount,
  changesHref,
  attentionSessions,
}: {
  onClose?: () => void
  closeButtonRef?: RefObject<HTMLButtonElement | null>
  projects?: Project[]
  waitingCount: number
  changesHref: string
  attentionSessions?: Record<string, SessionStatus>
}) {
  const [location] = useLocation()
  const { projectId, sessionId } = parseRoute(location)

  const [overrides, setOverrides] = useState<{ routeProject?: string; map: Record<string, boolean> }>({
    routeProject: projectId,
    map: {},
  })
  const activeMap = overrides.routeProject === projectId ? overrides.map : {}
  const defaultExpandedId = projectId ?? projects?.[0]?.id

  const toggleProject = (id: string, currentExpanded: boolean) => {
    setOverrides((prev) => {
      const base = prev.routeProject === projectId ? prev.map : {}
      return { routeProject: projectId, map: { ...base, [id]: !currentExpanded } }
    })
  }

  return (
    <>
      <div className="sidebar-brand">
        <Link className="sidebar-brand-link" href="/">
          <AppMark />
          <span>Tether</span>
        </Link>
        {onClose && (
          <button
            ref={closeButtonRef}
            type="button"
            className="drawer-close"
            onClick={onClose}
            aria-label="Close navigation"
          >
            <X size={20} strokeWidth={1.75} aria-hidden="true" />
          </button>
        )}
      </div>

      <DrawerUsageMeter />

      <div className="sidebar-scroll">
        <nav className="sidebar-nav" aria-label="Primary">
          <Link className={`sidebar-nav-link${location === '/' ? ' is-active' : ''}`} href="/">
            <FolderOpen size={20} strokeWidth={1.8} aria-hidden="true" />
            <span>Projects</span>
          </Link>
          <Link className={`sidebar-nav-link${location === '/waiting' ? ' is-active' : ''}`} href="/waiting">
            <Bell size={20} strokeWidth={1.8} aria-hidden="true" />
            <span>Waiting</span>
            {waitingCount > 0 && <span className="sidebar-nav-badge">{waitingCount}</span>}
          </Link>
          <Link className={`sidebar-nav-link${location.endsWith('/changes') ? ' is-active' : ''}`} href={changesHref}>
            <GitBranch size={20} strokeWidth={1.8} aria-hidden="true" />
            <span>Changes</span>
          </Link>
          <Link className={`sidebar-nav-link${location === '/usage' ? ' is-active' : ''}`} href="/usage">
            <BarChart3 size={20} strokeWidth={1.8} aria-hidden="true" />
            <span>Usage</span>
          </Link>
          <Link className={`sidebar-nav-link${location === '/search' ? ' is-active' : ''}`} href="/search">
            <Search size={20} strokeWidth={1.8} aria-hidden="true" />
            <span>Search</span>
          </Link>
          <Link className={`sidebar-nav-link${location === '/history' ? ' is-active' : ''}`} href="/history">
            <Clock size={20} strokeWidth={1.8} aria-hidden="true" />
            <span>History</span>
          </Link>
          <Link className={`sidebar-nav-link${location === '/diagnostics' ? ' is-active' : ''}`} href="/diagnostics">
            <Wifi size={20} strokeWidth={1.8} aria-hidden="true" />
            <span>Diagnostics</span>
          </Link>
          <Link className={`sidebar-nav-link${location === '/settings' ? ' is-active' : ''}`} href="/settings">
            <SlidersHorizontal size={20} strokeWidth={1.8} aria-hidden="true" />
            <span>Settings</span>
          </Link>
        </nav>

        <div className="sidebar-groups">
          {projects?.map((project) => {
            const expanded = activeMap[project.id] ?? project.id === defaultExpandedId
            return (
              <ProjectGroup
                key={project.id}
                project={project}
                expanded={expanded}
                isCurrentProject={project.id === projectId}
                currentSessionId={sessionId}
                attentionSessions={attentionSessions}
                onToggle={() => toggleProject(project.id, expanded)}
              />
            )
          })}
        </div>
      </div>
    </>
  )
}

function ProjectGroup({
  project,
  expanded,
  isCurrentProject,
  currentSessionId,
  attentionSessions,
  onToggle,
}: {
  project: Project
  expanded: boolean
  isCurrentProject: boolean
  currentSessionId?: string
  attentionSessions?: Record<string, SessionStatus>
  onToggle: () => void
}) {
  const encodedProject = encodeURIComponent(project.id)
  const status = projectStatus(attentionSessions, project.id)

  return (
    <section className="sidebar-group">
      <div className="sidebar-group-header">
        <button
          type="button"
          className={`sidebar-group-toggle${isCurrentProject ? ' is-active' : ''}`}
          aria-expanded={expanded}
          onClick={onToggle}
          title={project.path || project.name}
        >
          {expanded ? (
            <ChevronDown size={16} strokeWidth={1.8} className="sidebar-group-chevron" aria-hidden="true" />
          ) : (
            <ChevronRight size={16} strokeWidth={1.8} className="sidebar-group-chevron" aria-hidden="true" />
          )}
          <NavStatusDot status={status} />
          <span className="truncate">{project.name}</span>
          {project.muted && <BellOff size={12} strokeWidth={1.75} className="sidebar-muted-icon" aria-label="Muted" />}
        </button>
      </div>

      {expanded && (
        <ProjectGroupSessions
          projectId={project.id}
          encodedProject={encodedProject}
          isCurrentProject={isCurrentProject}
          currentSessionId={currentSessionId}
          attentionSessions={attentionSessions}
        />
      )}
    </section>
  )
}

function ProjectGroupSessions({
  projectId,
  encodedProject,
  isCurrentProject,
  currentSessionId,
  attentionSessions,
}: {
  projectId: string
  encodedProject: string
  isCurrentProject: boolean
  currentSessionId?: string
  attentionSessions?: Record<string, SessionStatus>
}) {
  const sessions = useApi<SessionSummary[]>(`/api/projects/${encodedProject}/sessions`)
  useLiveChanges(sessions.reload, (change) => change.project === projectId)

  const visibleSessions = sessions.data?.filter((session) => !session.archived) ?? []
  const shownSessions = visibleSessions.slice(0, maxGroupChats)

  return (
    <div className="sidebar-group-chats">
      {visibleSessions.length === 0 && sessions.data && <p className="sidebar-empty-hint">No active chats.</p>}
      <ul className="sidebar-list">
        {shownSessions.map((session) => {
          const active = isCurrentProject && session.id === currentSessionId
          return (
            <li key={session.id}>
              <Link
                className={`sidebar-item${active ? ' is-active' : ''}`}
                href={`/p/${encodedProject}/s/${encodeURIComponent(session.id)}`}
                title={session.title}
                aria-current={active ? 'page' : undefined}
              >
                <NavStatusDot status={attentionSessions?.[`${projectId}/${session.id}`]} />
                {session.pinned && <Pin size={12} strokeWidth={2} className="sidebar-pin-icon" aria-label="Pinned" />}
                <span className="truncate">{session.title}</span>
                <AgentBadge agent={session.agent} />
              </Link>
            </li>
          )
        })}
      </ul>
      <Link className="sidebar-item sidebar-item-muted" href={`/p/${encodedProject}/changes`}>
        <GitBranch size={16} strokeWidth={1.8} aria-hidden="true" />
        <span>Changes</span>
      </Link>
      <Link className="sidebar-item sidebar-item-strong" href={`/p/${encodedProject}/new`}>
        <Plus size={16} strokeWidth={1.8} aria-hidden="true" />
        <span>New chat</span>
      </Link>
      {visibleSessions.length > maxGroupChats && (
        <Link className="sidebar-show-all" href={`/p/${encodedProject}`}>
          Show all ({visibleSessions.length})
        </Link>
      )}
    </div>
  )
}
