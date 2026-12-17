import { BarChart3, BellOff, FolderOpen, Search, Settings } from 'lucide-react'
import { Link } from 'wouter'
import { useApi } from '../api'
import DrawerButton from '../components/DrawerButton'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import PermissionCard from '../components/PermissionCard'
import PushPrompt from '../components/PushPrompt'
import ReloadButton from '../components/ReloadButton'
import SetupChecklist from '../components/SetupChecklist'
import { ListSkeleton } from '../components/Skeleton'
import StatusDot from '../components/StatusDot'
import StopAllButton from '../components/StopAllButton'
import UsageBar from '../components/UsageBar'
import { formatAgo } from '../format'
import { useAttention, useLiveChanges } from '../live'
import { projectStatus } from '../status'
import type { Project } from '../types'
import './projects.css'

export default function Projects({ local = true }: { local?: boolean }) {
  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(projects.reload)
  const attention = useAttention()
  const waiting = attention.data?.permissions ?? []
  const hasRunning = Object.keys(attention.data?.tether ?? {}).length > 0
  const showStopAll = hasRunning || waiting.length > 0

  return (
    <main className="page">
      <header className="page-header">
        <DrawerButton />
        <h1>Projects</h1>
        <IconLink href="/search" label="Search">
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
        <section className="waiting">
          <h2>Waiting for you</h2>
          {waiting.map((request) => (
            <PermissionCard key={request.id} request={request} showSession />
          ))}
        </section>
      )}
      {projects.error && <p className="form-error">{projects.error.message}</p>}
      {projects.loading && !projects.data && <ListSkeleton />}
      {projects.data?.length === 0 && (
        <EmptyState
          icon={<FolderOpen size={22} strokeWidth={1.75} />}
          description="Start a Claude Code session in any project folder on your computer to see it here."
          action={
            <Link className="secondary-button" href="/settings">
              Check connection
            </Link>
          }
        />
      )}
      <ul className="list">
        {projects.data?.map((project) => (
          <li key={project.id}>
            <Link className="list-row" href={`/p/${encodeURIComponent(project.id)}`}>
              <div className="list-main">
                <strong>
                  <StatusDot status={projectStatus(attention.data?.sessions, project.id)} />
                  {project.name}
                  {project.muted && <BellOff size={14} strokeWidth={2} className="project-muted-icon" aria-label="Notifications muted" />}
                </strong>
                <span className="hint truncate">{project.path || project.id}</span>
              </div>
              <div className="list-side">
                <span>{formatAgo(project.lastActive)}</span>
                <span className="hint">
                  {project.sessionCount} {project.sessionCount === 1 ? 'session' : 'sessions'}
                </span>
              </div>
            </Link>
          </li>
        ))}
      </ul>
    </main>
  )
}
