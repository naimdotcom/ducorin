import { BarChart3, BellOff, FolderOpen, GitBranch, Pin, Plus, Search, Settings } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { Link, useLocation } from 'wouter'
import { useApi } from '../api'
import { useAttention, useLiveChanges } from '../live'
import { projectStatus } from '../status'
import type { Project, SessionSummary } from '../types'
import AppMark from './AppMark'
import StatusDot from './StatusDot'
import './shell.css'

const desktopQuery = '(min-width: 900px)'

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
  if (!isDesktop) return <>{children}</>

  return (
    <div className="app-shell">
      <Sidebar />
      <div className="app-content">{children}</div>
    </div>
  )
}

function Sidebar() {
  const [location] = useLocation()
  const { projectId, sessionId } = parseRoute(location)
  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(projects.reload)
  const attention = useAttention()

  const encodedProject = projectId ? encodeURIComponent(projectId) : undefined
  const sessions = useApi<SessionSummary[]>(encodedProject ? `/api/projects/${encodedProject}/sessions` : null)
  useLiveChanges(sessions.reload, (change) => change.project === projectId)

  const selectedProject = projects.data?.find((each) => each.id === projectId)
  const visibleSessions = sessions.data?.filter((session) => !session.archived) ?? []

  return (
    <aside className="app-sidebar" aria-label="Workspace navigation">
      <div className="sidebar-brand">
        <Link className="sidebar-brand-link" href="/">
          <AppMark />
          <span>Tether</span>
        </Link>
      </div>

      <nav className="sidebar-nav" aria-label="Primary">
        <Link className={`sidebar-nav-link${location === '/' ? ' is-active' : ''}`} href="/">
          <FolderOpen size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>Projects</span>
        </Link>
        <Link className={`sidebar-nav-link${location === '/search' ? ' is-active' : ''}`} href="/search">
          <Search size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>Search</span>
        </Link>
        <Link className={`sidebar-nav-link${location === '/usage' ? ' is-active' : ''}`} href="/usage">
          <BarChart3 size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>Usage</span>
        </Link>
        <Link className={`sidebar-nav-link${location === '/settings' ? ' is-active' : ''}`} href="/settings">
          <Settings size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>Settings</span>
        </Link>
      </nav>

      <div className="sidebar-scroll">
        <section className="sidebar-section">
          <div className="sidebar-section-header">
            <span>Projects</span>
          </div>
          <ul className="sidebar-list">
            {projects.data?.map((project) => {
              const active = project.id === projectId
              return (
                <li key={project.id}>
                  <Link
                    className={`sidebar-item${active ? ' is-active' : ''}`}
                    href={`/p/${encodeURIComponent(project.id)}`}
                    title={project.path || project.name}
                  >
                    <StatusDot status={projectStatus(attention.data?.sessions, project.id)} />
                    <span className="truncate">{project.name}</span>
                    {project.muted && <BellOff size={13} strokeWidth={1.75} className="sidebar-muted-icon" aria-label="Muted" />}
                  </Link>
                </li>
              )
            })}
          </ul>
        </section>

        {projectId && encodedProject && (
          <section className="sidebar-section">
            <div className="sidebar-section-header">
              <span className="truncate">{selectedProject?.name ?? 'Chats'}</span>
              <div className="sidebar-section-actions">
                <Link className="sidebar-icon-action" href={`/p/${encodedProject}/changes`} aria-label="Git changes" title="Git changes">
                  <GitBranch size={14} strokeWidth={1.75} aria-hidden="true" />
                </Link>
                <Link className="sidebar-icon-action" href={`/p/${encodedProject}/new`} aria-label="New chat" title="New chat">
                  <Plus size={15} strokeWidth={2} aria-hidden="true" />
                </Link>
              </div>
            </div>
            {visibleSessions.length === 0 && sessions.data && (
              <p className="sidebar-empty-hint">No active chats.</p>
            )}
            <ul className="sidebar-list">
              {visibleSessions.map((session) => {
                const active = session.id === sessionId
                return (
                  <li key={session.id}>
                    <Link
                      className={`sidebar-item${active ? ' is-active' : ''}`}
                      href={`/p/${encodedProject}/s/${encodeURIComponent(session.id)}`}
                      title={session.title}
                    >
                      <StatusDot status={attention.data?.sessions[`${projectId}/${session.id}`]} />
                      {session.pinned && <Pin size={12} strokeWidth={2} className="sidebar-pin-icon" aria-label="Pinned" />}
                      <span className="truncate">{session.title}</span>
                    </Link>
                  </li>
                )
              })}
            </ul>
          </section>
        )}
      </div>
    </aside>
  )
}
