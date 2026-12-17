import { BarChart3, Settings } from 'lucide-react'
import { Link } from 'wouter'
import { useApi } from '../api'
import IconLink from '../components/IconLink'
import PermissionCard from '../components/PermissionCard'
import PushPrompt from '../components/PushPrompt'
import ReloadButton from '../components/ReloadButton'
import StatusDot from '../components/StatusDot'
import UsageBar from '../components/UsageBar'
import { formatAgo } from '../format'
import { useAttention, useLiveChanges } from '../live'
import { projectStatus } from '../status'
import type { Project } from '../types'

export default function Projects({ local = true }: { local?: boolean }) {
  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(projects.reload)
  const attention = useAttention()
  const waiting = attention.data?.permissions ?? []

  return (
    <main className="page">
      <header className="page-header">
        <h1>Projects</h1>
        <IconLink href="/usage" label="Usage">
          <BarChart3 size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <ReloadButton />
        <IconLink href="/settings" label="Settings">
          <Settings size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
      </header>
      <PushPrompt local={local} />
      <UsageBar />
      {waiting.length > 0 && (
        <section className="waiting">
          <h2>Waiting for you</h2>
          {waiting.map((request) => (
            <PermissionCard key={request.id} request={request} showSession />
          ))}
        </section>
      )}
      {projects.error && <p className="form-error">{projects.error.message}</p>}
      {projects.data?.length === 0 && <p className="hint">No Claude Code sessions found yet.</p>}
      <ul className="list">
        {projects.data?.map((project) => (
          <li key={project.id}>
            <Link className="list-row" href={`/p/${encodeURIComponent(project.id)}`}>
              <div className="list-main">
                <strong>
                  <StatusDot status={projectStatus(attention.data?.sessions, project.id)} />
                  {project.name}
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
