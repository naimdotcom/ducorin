import { BarChart3, BellOff, FolderOpen, Search, Settings } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'wouter'
import { useApi } from '../api'
import AddProject from '../components/AddProject'
import DrawerButton from '../components/DrawerButton'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import NoAgent from '../components/NoAgent'
import PermissionCard from '../components/PermissionCard'
import PushPrompt from '../components/PushPrompt'
import ReloadButton from '../components/ReloadButton'
import SetupChecklist from '../components/SetupChecklist'
import { ListSkeleton } from '../components/Skeleton'
import StopAllButton from '../components/StopAllButton'
import UsageBar from '../components/UsageBar'
import { formatAgo } from '../format'
import { useAttention, useLiveChanges } from '../live'
import { projectStatus } from '../status'
import type { PermissionRequest, Project, SessionStatus } from '../types'
import './projects.css'

function waitingPreview(request: PermissionRequest): string {
  const input = request.toolInput ?? {}
  if (request.toolName === 'Bash') {
    const cmd = typeof input.command === 'string' ? input.command : ''
    const desc = typeof input.description === 'string' ? input.description : ''
    return cmd ? `Run ${cmd}` : desc || 'Run command'
  }
  if (request.toolName === 'AskUserQuestion') return 'Question waiting'
  const filePath = typeof input.file_path === 'string' ? input.file_path : ''
  return filePath ? `${request.toolName} ${filePath}` : request.toolName
}

function dotClass(status: SessionStatus | undefined): string {
  if (status === 'needs_you') return 'project-dot project-dot-needs_you'
  if (status === 'working') return 'project-dot project-dot-working'
  return 'project-dot project-dot-idle'
}

export default function Projects({ local = true }: { local?: boolean }) {
  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(projects.reload)
  const attention = useAttention()
  const waiting = attention.data?.permissions ?? []
  const hasRunning = Object.keys(attention.data?.tether ?? {}).length > 0
  const showStopAll = hasRunning || waiting.length > 0
  const [reviewOpen, setReviewOpen] = useState(false)

  return (
    <main className="page">
      <header className="page-header">
        <DrawerButton />
        <h1>Projects</h1>
        <IconLink href="/search" label="Search all projects">
          <Search size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <IconLink href="/usage" label="Usage">
          <BarChart3 size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <ReloadButton />
        <IconLink href="/settings" label="Settings">
          <Settings size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
      </header>
      <PushPrompt local={local} />
      <SetupChecklist local={local} />
      <UsageBar />
      {showStopAll && (
        <div style={{ marginBottom: 12 }}>
          <StopAllButton fullWidth onStopped={attention.reload} />
        </div>
      )}
      {waiting.length > 0 && (
        <>
          <button
            type="button"
            className="waiting-banner"
            aria-expanded={reviewOpen}
            onClick={() => setReviewOpen((open) => !open)}
          >
            <span className="waiting-banner-text">
              <span className="waiting-banner-title">
                {waiting.length} waiting for you
              </span>
              <span className="waiting-banner-sub">
                {waiting[0].projectName} · {waitingPreview(waiting[0])}
              </span>
            </span>
            <span className="waiting-banner-pill">{reviewOpen ? 'Hide' : 'Review'}</span>
          </button>
          {reviewOpen && (
            <section className="waiting-cards">
              {waiting.map((request) => (
                <PermissionCard key={request.id} request={request} showSession />
              ))}
            </section>
          )}
        </>
      )}
      <NoAgent />
      {projects.error && <p className="form-error">{projects.error.message}</p>}
      {projects.loading && !projects.data && <ListSkeleton />}
      {projects.data?.length === 0 && (
        <EmptyState
          icon={<FolderOpen size={22} strokeWidth={1.75} />}
          description="Add a folder below, or start a chat in one on your computer to see it here."
          action={
            <Link className="secondary-button" href="/settings">
              Check connection
            </Link>
          }
        />
      )}
      {projects.data && projects.data.length > 0 && (
        <>
          <div className="projects-section-label">All projects</div>
          <ul className="projects-list">
            {projects.data.map((project) => {
              const status = projectStatus(attention.data?.sessions, project.id)
              return (
                <li key={project.id}>
                  <Link className="project-row" href={`/p/${encodeURIComponent(project.id)}`}>
                    <span className={dotClass(status)} aria-hidden="true" />
                    <div className="project-row-main">
                      <div className="project-row-name">
                        {project.name}
                        {project.muted && <BellOff size={14} strokeWidth={2} className="project-muted-icon" aria-label="Notifications muted" />}
                      </div>
                      <div className="project-row-meta">
                        {project.path || project.id} · {project.sessionCount} {project.sessionCount === 1 ? 'chat' : 'chats'}
                      </div>
                    </div>
                    <span className="project-row-side">
                      {status === 'needs_you' ? (
                        <span className="status-pill status-pill-needs_you">Needs you</span>
                      ) : status === 'working' ? (
                        <span className="status-pill status-pill-working">Working</span>
                      ) : (
                        formatAgo(project.lastActive)
                      )}
                    </span>
                  </Link>
                </li>
              )
            })}
          </ul>
        </>
      )}
      {projects.data && <AddProject />}
    </main>
  )
}
