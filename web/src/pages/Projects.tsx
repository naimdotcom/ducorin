import { Link } from 'wouter'
import { useApi } from '../api'
import { formatAgo } from '../format'
import { useLiveChanges } from '../live'
import type { Project } from '../types'

export default function Projects() {
  const projects = useApi<Project[]>('/api/projects')
  useLiveChanges(projects.reload)

  return (
    <main className="page">
      <header className="page-header">
        <h1>Projects</h1>
        <Link className="link-button" href="/settings">
          Settings
        </Link>
      </header>
      {projects.error && <p className="form-error">{projects.error.message}</p>}
      {projects.data?.length === 0 && <p className="hint">No Claude Code sessions found yet.</p>}
      <ul className="list">
        {projects.data?.map((project) => (
          <li key={project.id}>
            <Link className="list-row" href={`/p/${encodeURIComponent(project.id)}`}>
              <div className="list-main">
                <strong>{project.name}</strong>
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
