import { BellOff, ChevronRight, Folder, FolderOpen, Plus, Search } from 'lucide-react'
import { Link } from 'wouter'
import { useAgentFilter } from '../agentFilterContext'
import { useApi } from '../api'
import { useAgents } from '../chat/useAgent'
import AddProject from '../components/AddProject'
import { AgentTileStack } from '../components/AgentBadge'
import AgentFilterChips from '../components/AgentFilterChips'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import NoAgent from '../components/NoAgent'
import { InstallPopup } from '../components/InstallPrompt'
import OfflineBanner from '../components/OfflineBanner'
import PhoneSetupGuide from '../components/PhoneSetupGuide'
import { HomeSkeleton } from '../components/Skeleton'
import StatusDot from '../components/StatusDot'
import UsageBar from '../components/UsageBar'
import { formatAgo } from '../format'
import { useAttention, useLiveChanges } from '../live'
import {
  projectNeedsYouCount,
  projectStatusForAgent,
  waitingBreakdown,
  workingAgentIds,
} from '../status'
import type { Project } from '../types'
import './projects.css'

export default function Projects({ local = true }: { local?: boolean }) {
  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(projects.reload)
  const attention = useAttention()
  const agents = useAgents().data
  const [agentFilter] = useAgentFilter()

  const allWaiting = attention.data?.permissions ?? []
  const waiting = agentFilter ? allWaiting.filter((request) => request.agent === agentFilter) : allWaiting
  const workingIds = workingAgentIds(attention.data)
  const noAgentReady = Boolean(agents && !agents.some((agent) => agent.state === 'ready'))
  const isOffline = Boolean(projects.error)
  const firstProjectId = projects.data?.[0]?.id

  const visibleProjects = projects.data
    ? projects.data.filter((project) => !agentFilter || project.agents.includes(agentFilter))
    : undefined

  const sortedProjects = visibleProjects
    ? [...visibleProjects].sort((a, b) => {
        const rank = (project: Project) => {
          const status = projectStatusForAgent(attention.data, project.id, agentFilter)
          if (status === 'needs_you') return 0
          if (status === 'working') return 1
          if (project.muted) return 3
          return 2
        }
        return rank(a) - rank(b)
      })
    : undefined

  return (
    <main className="page home-page">
      <header className="large-page-header">
        <h1 className="large-title">Home</h1>
        {!noAgentReady && !isOffline && (
          <>
            <IconLink href="/search" label="Search all projects">
              <Search size={21} strokeWidth={1.85} aria-hidden="true" />
            </IconLink>
            {firstProjectId && (
              <IconLink href={`/p/${encodeURIComponent(firstProjectId)}/new`} label="New chat">
                <Plus size={22} strokeWidth={1.9} aria-hidden="true" />
              </IconLink>
            )}
          </>
        )}
      </header>

      {isOffline && (
        <div className="home-offline-banner">
          <OfflineBanner />
        </div>
      )}

      {!isOffline && <InstallPopup />}

      {local && attention.data?.phoneSetup && (
        <PhoneSetupGuide setup={attention.data.phoneSetup} />
      )}

      {projects.loading && !projects.data && !noAgentReady && <HomeSkeleton />}

      {noAgentReady && !isOffline && <NoAgent local={local} />}

      {!noAgentReady && projects.data && (
        <>
          {!isOffline && (
            <>
              <AgentFilterChips allLabel="All" workingIds={workingIds} />

              {waiting.length > 0 && (
                <section className="home-needs-banner" aria-label="Needs your attention">
                  <StatusDot status="needs_you" decorative />
                  <div className="home-needs-text">
                    <div className="home-needs-title">
                      {waiting.length} {waiting.length === 1 ? 'needs' : 'need'} you
                    </div>
                    <div className="home-needs-sub">{waitingBreakdown(waiting)}</div>
                  </div>
                  <Link className="btn btn-primary btn-sm" href="/waiting">
                    <span>Review</span>
                    <ChevronRight size={15} strokeWidth={2.2} aria-hidden="true" />
                  </Link>
                </section>
              )}

              <UsageBar slim />
            </>
          )}

          {sortedProjects && sortedProjects.length === 0 && !isOffline && (
            agentFilter && projects.data.length > 0 ? (
              <EmptyState
                icon={<FolderOpen size={24} strokeWidth={1.75} />}
                description="No projects have chats with this agent yet."
              />
            ) : (
              <EmptyState
                icon={<FolderOpen size={24} strokeWidth={1.75} />}
                description="Add a folder to start chatting with your coding agents."
                action={<AddProject label="Add folder" />}
              />
            )
          )}

          {sortedProjects && sortedProjects.length > 0 && (
            <section className={isOffline ? 'home-projects-offline' : undefined} aria-label="Projects">
              {!isOffline && (
                <div className="section-label home-projects-label">
                  <span>Projects</span>
                  <AddProject label="Add folder" variant="link" />
                </div>
              )}
              <ul className="ui-list home-projects-list">
                {sortedProjects.map((project) => {
                  const status = isOffline ? undefined : projectStatusForAgent(attention.data, project.id, agentFilter)
                  const needsCount = isOffline ? 0 : projectNeedsYouCount(attention.data?.permissions, project.id, agentFilter)
                  const projectAgents = isOffline ? [] : project.agents
                  const chatLabel = `${project.sessionCount} ${project.sessionCount === 1 ? 'chat' : 'chats'}`
                  const ago = formatAgo(project.lastActive)

                  const subtitle = isOffline
                    ? `Last seen ${ago}`
                    : project.muted
                      ? `Muted · ${ago}`
                      : status === 'needs_you'
                        ? `${chatLabel} · ${needsCount || 1} ${(needsCount || 1) === 1 ? 'needs' : 'need'} you`
                        : status === 'working'
                          ? `${chatLabel} · ${ago}`
                          : `${ago} · ${chatLabel}`

                  const rowClass = [
                    'ui-row',
                    status === 'needs_you' ? 'ui-row-hot' : '',
                    project.muted && !isOffline ? 'ui-row-dim' : '',
                  ]
                    .filter(Boolean)
                    .join(' ')

                  return (
                    <li key={project.id}>
                      <Link className={rowClass} href={`/p/${encodeURIComponent(project.id)}`}>
                        <span className="ui-row-icon" aria-hidden="true">
                          {project.muted ? (
                            <BellOff size={20} strokeWidth={1.75} />
                          ) : (
                            <Folder size={20} strokeWidth={1.75} />
                          )}
                        </span>
                        <div className="ui-row-main">
                          <div className="ui-row-title">{project.name}</div>
                          <div className="ui-row-sub">{subtitle}</div>
                        </div>
                        {!isOffline && (status === 'needs_you' || status === 'working' || projectAgents.length > 0) && (
                          <div className="ui-row-side">
                            {projectAgents.length > 0 && <AgentTileStack agents={projectAgents} size={20} />}
                            {status === 'needs_you' ? (
                              <span className="count-badge">{needsCount > 0 ? needsCount : '!'}</span>
                            ) : status === 'working' ? (
                              <span className="status-label status-label-working">
                                <StatusDot status="working" size="sm" decorative />
                                <span>Working</span>
                              </span>
                            ) : null}
                          </div>
                        )}
                      </Link>
                    </li>
                  )
                })}
              </ul>
            </section>
          )}
        </>
      )}

      {isOffline && (
        <div className="home-offline-footer">
          <Link className="btn btn-secondary btn-block" href="/diagnostics">
            Open diagnostics
          </Link>
        </div>
      )}
    </main>
  )
}
