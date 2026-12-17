import {
  BarChart3,
  BellOff,
  ChevronDown,
  ChevronRight,
  FolderOpen,
  GitBranch,
  Pin,
  Plus,
  Search,
  Settings,
  X,
} from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { Link, useLocation } from 'wouter'
import { useApi } from '../api'
import { useAttention, useLiveChanges } from '../live'
import { projectStatus } from '../status'
import type { Project, SessionStatus, SessionSummary } from '../types'
import AppMark from './AppMark'
import { DrawerContext } from './drawerContext'
import StatusDot from './StatusDot'
import UsageBar from './UsageBar'
import './drawer.css'
import './shell.css'

const desktopQuery = '(min-width: 900px)'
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

function parseRoute(location: string): { projectId?: string; sessionId?: string } {
  const match = /^\/p\/([^/]+)(?:\/s\/([^/]+))?/.exec(location)
  if (!match) return {}
  return {
    projectId: decodeURIComponent(match[1]),
    sessionId: match[2] ? decodeURIComponent(match[2]) : undefined,
  }
}

export default function Shell({ children }: { children: ReactNode }) {
  const isDesktop = useIsDesktop()
  const [location] = useLocation()
  const [drawer, setDrawer] = useState<'unopened' | 'closed' | string>('unopened')
  const triggerRef = useRef<HTMLElement | null>(null)
  const prevOpenRef = useRef(false)
  const prevLocationRef = useRef(location)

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

  return (
    <DrawerContext.Provider value={contextValue}>
      {isDesktop ? (
        <div className="app-shell">
          <aside className="app-sidebar" aria-label="Workspace navigation">
            <WorkspaceNav />
          </aside>
          <div className="app-content">{children}</div>
        </div>
      ) : (
        <>
          {children}
          {drawer !== 'unopened' && <MobileDrawer isOpen={isOpen} onClose={closeDrawer} />}
        </>
      )}
    </DrawerContext.Provider>
  )
}

function MobileDrawer({ isOpen, onClose }: { isOpen: boolean; onClose: () => void }) {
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
        <WorkspaceNav onClose={onClose} closeButtonRef={closeButtonRef} />
      </aside>
    </>,
    document.body,
  )
}

function WorkspaceNav({ onClose, closeButtonRef }: { onClose?: () => void; closeButtonRef?: RefObject<HTMLButtonElement | null> }) {
  const [location] = useLocation()
  const { projectId, sessionId } = parseRoute(location)
  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(projects.reload)
  const attention = useAttention()

  const [overrides, setOverrides] = useState<{ routeProject?: string; map: Record<string, boolean> }>({
    routeProject: projectId,
    map: {},
  })
  const activeMap = overrides.routeProject === projectId ? overrides.map : {}
  const defaultExpandedId = projectId ?? projects.data?.[0]?.id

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

      <div className="sidebar-usage">
        <UsageBar compact />
      </div>

      <nav className="sidebar-nav" aria-label="Primary">
        <Link className={`sidebar-nav-link${location === '/' ? ' is-active' : ''}`} href="/">
          <FolderOpen size={20} strokeWidth={1.8} aria-hidden="true" />
          <span>Projects</span>
        </Link>
        <Link className={`sidebar-nav-link${location === '/search' ? ' is-active' : ''}`} href="/search">
          <Search size={20} strokeWidth={1.8} aria-hidden="true" />
          <span>Search</span>
        </Link>
        <Link className={`sidebar-nav-link${location === '/usage' ? ' is-active' : ''}`} href="/usage">
          <BarChart3 size={20} strokeWidth={1.8} aria-hidden="true" />
          <span>Usage</span>
        </Link>
        <Link className={`sidebar-nav-link${location === '/settings' ? ' is-active' : ''}`} href="/settings">
          <Settings size={20} strokeWidth={1.8} aria-hidden="true" />
          <span>Settings</span>
        </Link>
      </nav>

      <div className="sidebar-scroll">
        <div className="sidebar-groups">
          {projects.data?.map((project) => {
            const expanded = activeMap[project.id] ?? project.id === defaultExpandedId
            return (
              <ProjectGroup
                key={project.id}
                project={project}
                expanded={expanded}
                isCurrentProject={project.id === projectId}
                currentSessionId={sessionId}
                attentionSessions={attention.data?.sessions}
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
          <StatusDot status={projectStatus(attentionSessions, project.id)} />
          <span className="truncate">{project.name}</span>
          {project.muted && <BellOff size={12} strokeWidth={1.75} className="sidebar-muted-icon" aria-label="Muted" />}
        </button>
        <div className="sidebar-section-actions">
          <Link
            className="sidebar-icon-action"
            href={`/p/${encodedProject}/changes`}
            aria-label={`Git changes in ${project.name}`}
            title="Git changes"
          >
            <GitBranch size={14} strokeWidth={1.75} aria-hidden="true" />
          </Link>
          <Link
            className="sidebar-icon-action"
            href={`/p/${encodedProject}/new`}
            aria-label={`New chat in ${project.name}`}
            title="New chat"
          >
            <Plus size={15} strokeWidth={2} aria-hidden="true" />
          </Link>
        </div>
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
                <StatusDot status={attentionSessions?.[`${projectId}/${session.id}`]} />
                {session.pinned && <Pin size={12} strokeWidth={2} className="sidebar-pin-icon" aria-label="Pinned" />}
                <span className="truncate">{session.title}</span>
              </Link>
            </li>
          )
        })}
      </ul>
      {visibleSessions.length > maxGroupChats && (
        <Link className="sidebar-show-all" href={`/p/${encodedProject}`}>
          Show all ({visibleSessions.length})
        </Link>
      )}
    </div>
  )
}
