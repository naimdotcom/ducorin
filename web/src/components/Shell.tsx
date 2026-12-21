import {
  BarChart3,
  Bell,
  BellOff,
  GitBranch,
  Home,
  Plus,
  Search,
  Settings,
  User,
} from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { Link, useLocation } from 'wouter'
import { useAgentFilter } from '../agentFilterContext'
import { useApi } from '../api'
import { formatAgo } from '../format'
import { useAttention, useLiveChanges } from '../live'
import { readLastChangesProject } from '../pages/gitHelpers'
import { projectNeedsYouCount, projectStatusForAgent, sessionNeedsYouCount, workingAgentIds } from '../status'
import type { Attention, PermissionRequest, Project, SessionStatus, SessionSummary, UsageReport } from '../types'
import AgentBadge from './AgentBadge'
import AgentFilterChips from './AgentFilterChips'
import AppMark from './AppMark'
import StatusDot from './StatusDot'
import UpdateBanner from './UpdateBanner'
import './shell.css'

const desktopQuery = '(min-width: 1024px)'

type FilterTab = 'all' | 'pinned' | 'archived'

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

function desktopSessionSubtitle(
  status: SessionStatus | undefined,
  session: SessionSummary,
  permissions: PermissionRequest[] | undefined,
  projectId: string,
): string {
  if (status === 'needs_you') {
    const request = permissions?.find((item) => item.project === projectId && item.session === session.id)
    if (request?.toolName === 'Bash') return 'Wants to run a command'
    if (request?.toolName === 'AskUserQuestion') return 'Has a question'
    return 'Needs you'
  }
  if (status === 'working') return 'Working'
  if (session.pinned) return `Pinned · ${formatAgo(session.lastActive)}`
  return formatAgo(session.lastActive)
}

export default function Shell({ children }: { children: ReactNode }) {
  const isDesktop = useIsDesktop()
  const [location] = useLocation()
  const { projectId, sessionId, isChat } = parseRoute(location)

  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(projects.reload)
  const attention = useAttention()
  const waitingCount = attention.data?.permissions.length ?? 0
  const workingIds = workingAgentIds(attention.data)
  const updatePending = attention.data?.updatePending === true

  const rememberedChangesProject = readLastChangesProject()
  const validRememberedProject =
    rememberedChangesProject &&
    (!projects.data || projects.data.some((item) => item.id === rememberedChangesProject))
      ? rememberedChangesProject
      : null
  const changesProjectId = projectId ?? validRememberedProject
  const changesHref = changesProjectId
    ? `/p/${encodeURIComponent(changesProjectId)}/changes`
    : '/changes'
  const activeProject = projectId ? projects.data?.find((item) => item.id === projectId) : undefined

  return isDesktop ? (
    <div className="app-shell">
      <aside className="app-sidebar" aria-label="Workspace navigation">
        <DesktopSidebar
          location={location}
          activeProjectId={projectId}
          projects={projects.data}
          waitingCount={waitingCount}
          changesHref={changesHref}
          workingIds={workingIds}
          attention={attention.data}
        />
      </aside>
      {projectId && (
        <DesktopProjectPanel
          projectId={projectId}
          projectName={activeProject?.name ?? projectId}
          currentSessionId={sessionId}
          permissions={attention.data?.permissions}
          attentionSessions={attention.data?.sessions}
        />
      )}
      <div className="app-content">
        {updatePending && <UpdateBanner />}
        {children}
      </div>
    </div>
  ) : (
    <div className="mobile-shell">
      <div className="mobile-content">
        {updatePending && <UpdateBanner />}
        {children}
      </div>
      {!isChat && (
        <BottomTabBar
          location={location}
          waitingCount={waitingCount}
          changesHref={changesHref}
        />
      )}
    </div>
  )
}

function BottomTabBar({
  location,
  waitingCount,
  changesHref,
}: {
  location: string
  waitingCount: number
  changesHref: string
}) {
  const isWaiting = location === '/waiting'
  const isChanges = location === '/changes' || location.endsWith('/changes')
  const isYou =
    location === '/you' ||
    location === '/usage' ||
    location === '/settings' ||
    location.startsWith('/settings/') ||
    location === '/history' ||
    location === '/diagnostics' ||
    location === '/connect' ||
    location === '/search'
  const isHome = location === '/' || (location.startsWith('/p/') && !isChanges)

  return (
    <nav className="bottom-tab-bar" aria-label="Primary navigation">
      <Link className={`bottom-tab${isHome ? ' is-active' : ''}`} href="/">
        <span className="bottom-tab-icon">
          <Home size={21} strokeWidth={1.85} aria-hidden="true" />
        </span>
        <span>Home</span>
      </Link>
      <Link className={`bottom-tab${isWaiting ? ' is-active' : ''}`} href="/waiting">
        <span className="bottom-tab-icon">
          <Bell size={21} strokeWidth={1.85} aria-hidden="true" />
          {waitingCount > 0 && <span className="count-badge count-badge-sm bottom-tab-badge">{waitingCount}</span>}
        </span>
        <span>Waiting</span>
      </Link>
      <Link className={`bottom-tab${isChanges ? ' is-active' : ''}`} href={changesHref}>
        <span className="bottom-tab-icon">
          <GitBranch size={21} strokeWidth={1.85} aria-hidden="true" />
        </span>
        <span>Changes</span>
      </Link>
      <Link className={`bottom-tab${isYou ? ' is-active' : ''}`} href="/you">
        <span className="bottom-tab-icon">
          <User size={21} strokeWidth={1.85} aria-hidden="true" />
        </span>
        <span>You</span>
      </Link>
    </nav>
  )
}

function SidebarUsageStrip() {
  const usage = useApi<UsageReport>('/api/usage')
  useLiveChanges(usage.reload)
  const limits = usage.data?.planLimits
  if (!limits?.rate_limits_available) return null
  const fiveHour = limits.rate_limits.five_hour
  const sevenDay = limits.rate_limits.seven_day
  if (!fiveHour && !sevenDay) return null

  const barValue = Math.min(100, Math.max(0, fiveHour?.utilization ?? sevenDay?.utilization ?? 0))

  return (
    <Link href="/usage" className="sidebar-usage-strip" aria-label="Plan limits">
      {fiveHour && <span className="sidebar-usage-label">5h {Math.round(fiveHour.utilization)}%</span>}
      <span className="sidebar-usage-track" aria-hidden="true">
        <span className="sidebar-usage-fill" style={{ width: `${barValue}%` }} />
      </span>
      {sevenDay && <span className="sidebar-usage-label">Wk {Math.round(sevenDay.utilization)}%</span>}
    </Link>
  )
}

function DesktopSidebar({
  location,
  activeProjectId,
  projects,
  waitingCount,
  changesHref,
  workingIds,
  attention,
}: {
  location: string
  activeProjectId?: string
  projects?: Project[]
  waitingCount: number
  changesHref: string
  workingIds: Set<string>
  attention?: Attention
}) {
  const [agentFilter] = useAgentFilter()
  const isChanges = location === '/changes' || location.endsWith('/changes')
  const isHome = location === '/' || (location.startsWith('/p/') && !isChanges && !activeProjectId)
  const visibleProjects = projects?.filter((project) => !agentFilter || project.agents.includes(agentFilter))

  return (
    <>
      <div className="sidebar-brand">
        <Link className="sidebar-brand-link" href="/">
          <AppMark />
          <span>Ducorin</span>
        </Link>
      </div>

      <div className="sidebar-scroll">
        <nav className="sidebar-nav" aria-label="Primary">
          <Link className={`sidebar-nav-link${isHome ? ' is-active' : ''}`} href="/">
            <Home size={18} strokeWidth={1.85} aria-hidden="true" />
            <span>Home</span>
          </Link>
          <Link className={`sidebar-nav-link${location === '/waiting' ? ' is-active' : ''}`} href="/waiting">
            <Bell size={18} strokeWidth={1.85} aria-hidden="true" />
            <span>Waiting</span>
            {waitingCount > 0 && <span className="count-badge">{waitingCount}</span>}
          </Link>
          <Link className={`sidebar-nav-link${isChanges ? ' is-active' : ''}`} href={changesHref}>
            <GitBranch size={18} strokeWidth={1.85} aria-hidden="true" />
            <span>Changes</span>
          </Link>
          <Link className={`sidebar-nav-link${location === '/usage' ? ' is-active' : ''}`} href="/usage">
            <BarChart3 size={18} strokeWidth={1.85} aria-hidden="true" />
            <span>Usage</span>
          </Link>
          <Link
            className={`sidebar-nav-link${location === '/settings' || location.startsWith('/settings/') ? ' is-active' : ''}`}
            href="/settings"
          >
            <Settings size={18} strokeWidth={1.85} aria-hidden="true" />
            <span>Settings</span>
          </Link>
        </nav>

        <div className="sidebar-section">
          <div className="sidebar-section-label">Agents</div>
          <div className="sidebar-agents-wrap">
            <AgentFilterChips compact wrap workingIds={workingIds} />
          </div>
        </div>

        <div className="sidebar-section">
          <div className="sidebar-section-label">Projects</div>
          <ul className="sidebar-projects-list">
            {visibleProjects?.map((project) => {
              const status = projectStatusForAgent(attention, project.id, agentFilter)
              const needsCount = projectNeedsYouCount(attention?.permissions, project.id, agentFilter)
              const isSelected = project.id === activeProjectId
              const rowClass = [
                'sidebar-project-row',
                status === 'needs_you' ? 'is-hot' : '',
                isSelected ? 'is-selected' : '',
                project.muted ? 'is-muted' : '',
              ]
                .filter(Boolean)
                .join(' ')

              return (
                <li key={project.id}>
                  <Link
                    className={rowClass}
                    href={`/p/${encodeURIComponent(project.id)}`}
                    title={project.path || project.name}
                    aria-current={isSelected ? 'page' : undefined}
                  >
                    <span className="truncate sidebar-project-name">{project.name}</span>
                    {project.muted && (
                      <BellOff size={13} strokeWidth={1.8} className="sidebar-muted-icon" aria-label="Muted" />
                    )}
                    {status === 'needs_you' ? (
                      <span className="count-badge">{needsCount > 0 ? needsCount : '!'}</span>
                    ) : status === 'working' ? (
                      <StatusDot status="working" size="sm" />
                    ) : null}
                  </Link>
                </li>
              )
            })}
          </ul>
        </div>
      </div>

      <SidebarUsageStrip />
    </>
  )
}

function DesktopProjectPanel({
  projectId,
  projectName,
  currentSessionId,
  permissions,
  attentionSessions,
}: {
  projectId: string
  projectName: string
  currentSessionId?: string
  permissions?: PermissionRequest[]
  attentionSessions?: Record<string, SessionStatus>
}) {
  const encodedProject = encodeURIComponent(projectId)
  const sessions = useApi<SessionSummary[]>(`/api/projects/${encodedProject}/sessions`)
  useLiveChanges(sessions.reload, (change) => change.project === projectId)
  const [tab, setTab] = useState<FilterTab>('all')
  const [agentFilter] = useAgentFilter()

  const visibleSessions = (sessions.data ?? [])
    .filter((session) => !agentFilter || session.agent === agentFilter)
    .filter((session) => {
      if (tab === 'pinned') return Boolean(session.pinned) && !session.archived
      if (tab === 'archived') return Boolean(session.archived)
      return !session.archived
    })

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

      <div className="desktop-sessions-controls">
        <Link className="search-field" href={`/p/${encodedProject}/search`}>
          <Search size={16} strokeWidth={1.85} aria-hidden="true" />
          <span className="truncate">Search chats</span>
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
      </div>

      <div className="desktop-sessions-list">
        {visibleSessions.map((session) => {
          const status = attentionSessions?.[`${projectId}/${session.id}`]
          const active = session.id === currentSessionId
          const count = sessionNeedsYouCount(permissions, projectId, session.id)
          const rowClass = [
            'ui-row',
            'desktop-session-row',
            status === 'needs_you' ? 'ui-row-hot' : '',
            active ? 'is-active' : '',
          ]
            .filter(Boolean)
            .join(' ')

          return (
            <Link
              key={session.id}
              className={rowClass}
              href={`/p/${encodedProject}/s/${encodeURIComponent(session.id)}`}
              aria-current={active ? 'page' : undefined}
            >
              <AgentBadge agent={session.agent} size={30} />
              <div className="ui-row-main">
                <div className="ui-row-title desktop-session-title">{session.title}</div>
                <div className="ui-row-sub">
                  {desktopSessionSubtitle(status, session, permissions, projectId)}
                </div>
              </div>
              {status === 'needs_you' && count > 1 ? (
                <span className="count-badge">{count}</span>
              ) : (
                <StatusDot status={status} showIdle />
              )}
            </Link>
          )
        })}
        {visibleSessions.length === 0 && sessions.data && (
          <p className="sidebar-empty-hint">
            {tab === 'pinned'
              ? 'No pinned chats.'
              : tab === 'archived'
                ? 'No archived chats.'
                : agentFilter
                  ? 'No chats for this agent.'
                  : 'No active chats.'}
          </p>
        )}
      </div>
    </section>
  )
}
