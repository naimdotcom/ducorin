import { CheckCircle2, ChevronLeft, FolderGit2, GitBranch, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'wouter'
import { useApi } from '../api'
import '../chat/chat.css'
import DrawerButton from '../components/DrawerButton'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import { ChangesSkeleton } from '../components/Skeleton'
import type { GitStatus, Project } from '../types'
import RepoCard from './RepoCard'
import { repoDisplayName, repoDomId } from './gitHelpers'
import './changes.css'

export default function Changes({ projectId }: { projectId: string }) {
  const encodedProject = encodeURIComponent(projectId)
  const status = useApi<GitStatus>(`/api/projects/${encodedProject}/git/status`)
  const projects = useApi<Project[]>('/api/projects')
  const project = projects.data?.find((each) => each.id === projectId)
  const [reloadTick, setReloadTick] = useState(0)
  const [selectedRepo, setSelectedRepo] = useState<string | null>(null)
  const [expandSignals, setExpandSignals] = useState<Record<string, number>>({})

  const refresh = () => {
    status.reload()
    setReloadTick((tick) => tick + 1)
  }

  const selectRepo = (repoName: string) => {
    setSelectedRepo(repoName)
    setExpandSignals((prev) => ({ ...prev, [repoName]: (prev[repoName] ?? 0) + 1 }))
    document.getElementById(repoDomId(repoName))?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  const repos = status.data?.repos ?? []

  return (
    <main className="page">
      <header className="page-header">
        <DrawerButton />
        <IconLink href={`/p/${encodedProject}`} label="Sessions">
          <ChevronLeft size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <h1 className="truncate">{project?.name ?? 'Source Control'}</h1>
        <button
          type="button"
          className="icon-button"
          onClick={refresh}
          aria-label="Refresh git status"
          title="Refresh git status"
        >
          <RefreshCw size={18} strokeWidth={1.75} aria-hidden="true" />
        </button>
      </header>
      {project?.path && <p className="hint truncate page-subtitle">{project.path}</p>}

      {status.error && <p className="form-error">{status.error.message}</p>}
      {!status.data && !status.error && <ChangesSkeleton />}

      {status.data && repos.length === 0 && (
        <EmptyState
          icon={<FolderGit2 size={22} strokeWidth={1.75} />}
          description="No git repositories found in this project folder."
          action={
            <Link className="secondary-button" href={`/p/${encodedProject}`}>
              Back to chats
            </Link>
          }
        />
      )}

      {status.data && repos.length > 0 && (
        <div className="changes-repos">
          {repos.length > 1 && (
            <section className="changes-overview" aria-label="Repositories">
              <h2 className="changes-overview-title">Repositories ({repos.length})</h2>
              <ul className="changes-overview-list">
                {repos.map((repo) => {
                  const title = repoDisplayName(repo.name, project?.name)
                  const isSelected = selectedRepo === repo.name
                  const dirtyCount = repo.files.length
                  return (
                    <li key={repo.name}>
                      <button
                        type="button"
                        className={`changes-overview-row${isSelected ? ' is-selected' : ''}`}
                        onClick={() => selectRepo(repo.name)}
                        aria-label={`Jump to ${title}`}
                      >
                        <span className="changes-overview-main">
                          <span className="changes-overview-name truncate">{title}</span>
                          <span className="changes-branch-pill">
                            <GitBranch size={12} strokeWidth={1.75} aria-hidden="true" />
                            <span>{repo.branch || 'HEAD'}</span>
                          </span>
                          {(repo.behind > 0 || repo.ahead > 0) && (
                            <span className="changes-ab">
                              {repo.behind > 0 && <span>↓{repo.behind}</span>}
                              {repo.ahead > 0 && <span>↑{repo.ahead}</span>}
                            </span>
                          )}
                        </span>
                        {dirtyCount === 0 ? (
                          <span className="changes-count-badge is-clean">
                            <CheckCircle2 size={12} strokeWidth={2} aria-hidden="true" />
                            <span>Clean</span>
                          </span>
                        ) : (
                          <span className="changes-count-badge">{dirtyCount}</span>
                        )}
                      </button>
                    </li>
                  )
                })}
              </ul>
            </section>
          )}

          {repos.map((repo) => (
            <RepoCard
              key={repo.name}
              projectId={projectId}
              projectName={project?.name}
              repo={repo}
              reloadTick={reloadTick}
              expandSignal={expandSignals[repo.name] ?? 0}
              onRefresh={refresh}
            />
          ))}
        </div>
      )}
    </main>
  )
}
