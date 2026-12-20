import { Check, Ellipsis, FolderGit2, GitBranch, Search } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Link, useLocation } from 'wouter'
import { useApi } from '../api'
import '../chat/chat.css'
import Sheet from '../chat/Sheet'
import EmptyState from '../components/EmptyState'
import { ChangesSkeleton } from '../components/Skeleton'
import type { GitStatus, Project } from '../types'
import RepoCard from './RepoCard'
import {
  repoDisplayName,
  writeLastChangesProject,
} from './gitHelpers'
import './changes.css'

type RepoFilter = 'all' | 'changed' | 'behind'

export default function Changes({ projectId }: { projectId?: string }) {
  const [, navigate] = useLocation()
  const projects = useApi<Project[]>('/api/projects')
  const encodedProject = projectId ? encodeURIComponent(projectId) : null
  const status = useApi<GitStatus>(encodedProject ? `/api/projects/${encodedProject}/git/status` : null)
  const project = projectId ? projects.data?.find((each) => each.id === projectId) : undefined

  const [reloadTick, setReloadTick] = useState(0)
  const [selectedRepo, setSelectedRepo] = useState<string | null>(null)
  const [viewMode, setViewMode] = useState<'repo' | 'all'>('repo')
  const [repoFilter, setRepoFilter] = useState<RepoFilter>('all')
  const [repoSheetOpen, setRepoSheetOpen] = useState(false)
  const [repoQuery, setRepoQuery] = useState('')
  const [moreSignal, setMoreSignal] = useState(0)

  useEffect(() => {
    if (projectId) {
      writeLastChangesProject(projectId)
    }
  }, [projectId])

  const refresh = () => {
    status.reload()
    setReloadTick((tick) => tick + 1)
  }

  const repos = status.data?.repos ?? []
  const activeRepo =
    repos.find((each) => each.name === selectedRepo) ??
    repos.find((each) => each.files.length > 0) ??
    repos[0]

  const changedRepoCount = repos.filter((repo) => repo.files.length > 0).length
  const behindRepoCount = repos.filter((repo) => repo.behind > 0).length

  const selectProject = (id: string) => {
    writeLastChangesProject(id)
    setSelectedRepo(null)
    setViewMode('repo')
    navigate(`/p/${encodeURIComponent(id)}/changes`)
  }

  const selectRepo = (repoName: string) => {
    setSelectedRepo(repoName)
    setViewMode('repo')
    setRepoSheetOpen(false)
  }

  const trimmedRepoQuery = repoQuery.trim().toLowerCase()
  const sheetRepos = repos.filter((repo) => {
    if (!trimmedRepoQuery) return true
    const title = repoDisplayName(repo.name, project?.name).toLowerCase()
    return title.includes(trimmedRepoQuery) || repo.branch.toLowerCase().includes(trimmedRepoQuery)
  })

  const filteredOverviewRepos = repos.filter((repo) => {
    if (repoFilter === 'changed') return repo.files.length > 0
    if (repoFilter === 'behind') return repo.behind > 0
    return true
  })

  const projectChips = projects.data && projects.data.length > 0 && (
    <div className="chips-row changes-project-chips" role="navigation" aria-label="Projects">
      {projects.data.map((item) => {
        const active = item.id === projectId
        return (
          <button
            key={item.id}
            type="button"
            className={`chip${active ? ' is-active' : ''}`}
            aria-pressed={active}
            onClick={() => selectProject(item.id)}
          >
            {item.name}
          </button>
        )
      })}
    </div>
  )

  return (
    <main className="page changes-page">
      <header className="large-page-header changes-header">
        <h1 className="large-title">Changes</h1>
        {projectId && activeRepo && viewMode === 'repo' && (
          <button
            type="button"
            className="icon-button"
            onClick={() => setMoreSignal((value) => value + 1)}
            aria-label="More git actions"
            title="More git actions"
          >
            <Ellipsis size={22} strokeWidth={1.85} aria-hidden="true" />
          </button>
        )}
      </header>

      {projectChips}

      {!projectId && (
        <div className="changes-state-pad">
          {projects.error && <p className="form-error">{projects.error.message}</p>}
          {projects.data && projects.data.length === 0 ? (
            <EmptyState
              icon={<FolderGit2 size={28} strokeWidth={1.6} />}
              description="No projects yet. Add a project on Home first."
              action={
                <Link className="btn btn-secondary" href="/">
                  Go to Home
                </Link>
              }
            />
          ) : (
            <EmptyState
              icon={<FolderGit2 size={28} strokeWidth={1.6} />}
              description="Pick a project above to inspect its changes and commit history."
            />
          )}
        </div>
      )}

      {projectId && status.error && <p className="form-error changes-state-pad">{status.error.message}</p>}
      {projectId && !status.data && !status.error && (
        <div className="changes-state-pad">
          <ChangesSkeleton />
        </div>
      )}

      {projectId && status.data && repos.length === 0 && (
        <div className="changes-state-pad">
          <EmptyState
            icon={<FolderGit2 size={28} strokeWidth={1.6} />}
            description="No git repositories found in this project folder."
            action={
              <Link className="btn btn-secondary" href={`/p/${encodeURIComponent(projectId)}`}>
                Back to chats
              </Link>
            }
          />
        </div>
      )}

      {projectId && status.data && repos.length > 0 && (
        <div className="changes-content">
          {repos.length > 1 && (
            <div className="changes-repo-picker">
              <button
                type="button"
                className="chip chip-sm changes-repo-picker-btn"
                onClick={() => {
                  setRepoQuery('')
                  setRepoSheetOpen(true)
                }}
                aria-label="Switch repository"
              >
                <FolderGit2 size={14} strokeWidth={1.8} aria-hidden="true" />
                <span>
                  {viewMode === 'all'
                    ? `All ${repos.length} repos`
                    : `${repoDisplayName(activeRepo.name, project?.name)} (${repos.length} repos)`}
                </span>
              </button>
            </div>
          )}

          {viewMode === 'all' && repos.length > 1 ? (
            <div className="changes-all-view">
              <div className="segmented changes-segmented" role="tablist" aria-label="Filter repositories">
                <button
                  type="button"
                  role="tab"
                  aria-selected={repoFilter === 'all'}
                  className={`segmented-item${repoFilter === 'all' ? ' is-active' : ''}`}
                  onClick={() => setRepoFilter('all')}
                >
                  All {repos.length}
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={repoFilter === 'changed'}
                  className={`segmented-item${repoFilter === 'changed' ? ' is-active' : ''}`}
                  onClick={() => setRepoFilter('changed')}
                >
                  Changed {changedRepoCount}
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={repoFilter === 'behind'}
                  className={`segmented-item${repoFilter === 'behind' ? ' is-active' : ''}`}
                  onClick={() => setRepoFilter('behind')}
                >
                  Behind {behindRepoCount}
                </button>
              </div>

              <div className="section-label">
                <span>
                  {project?.name ?? 'Repositories'} · {filteredOverviewRepos.length} repos
                </span>
              </div>

              <div className="changes-overview-list">
                {filteredOverviewRepos.map((repo) => {
                  const title = repoDisplayName(repo.name, project?.name)
                  const dirtyCount = repo.files.length
                  return (
                    <button
                      key={repo.name}
                      type="button"
                      className="ui-row changes-overview-row"
                      onClick={() => selectRepo(repo.name)}
                    >
                      <span className="ui-row-icon" aria-hidden="true">
                        <GitBranch size={19} strokeWidth={1.85} />
                      </span>
                      <div className="ui-row-main">
                        <div className="ui-row-title truncate">{title}</div>
                        <div className="ui-row-sub truncate">
                          {repo.branch || 'HEAD'}
                          {repo.ahead > 0 ? ` ↑${repo.ahead}` : ''}
                          {repo.behind > 0 ? ` ↓${repo.behind}` : ''}
                        </div>
                      </div>
                      {dirtyCount > 0 ? (
                        <span className="count-badge count-badge-sm">{dirtyCount}</span>
                      ) : repo.behind > 0 ? (
                        <span className="health-pill health-pill-warn">Behind</span>
                      ) : (
                        <span className="health-pill health-pill-ok">Clean</span>
                      )}
                    </button>
                  )
                })}
              </div>
            </div>
          ) : (
            activeRepo && (
              <RepoCard
                key={`${projectId}:${activeRepo.name}`}
                projectId={projectId}
                projectName={project?.name}
                repo={activeRepo}
                repoCount={repos.length}
                reloadTick={reloadTick}
                moreSignal={moreSignal}
                onOpenRepoPicker={() => {
                  setRepoQuery('')
                  setRepoSheetOpen(true)
                }}
                onRefresh={refresh}
              />
            )
          )}
        </div>
      )}

      {repoSheetOpen && (
        <Sheet title="Switch repository" onClose={() => setRepoSheetOpen(false)}>
          <div className="changes-sheet-stack">
            <div className="changes-search-wrap">
              <Search size={18} strokeWidth={1.8} className="changes-search-icon" aria-hidden="true" />
              <input
                type="search"
                className="changes-search-input"
                placeholder={`Search ${repos.length} repositories`}
                aria-label="Search repositories"
                value={repoQuery}
                onChange={(event) => setRepoQuery(event.target.value)}
                autoFocus
              />
            </div>

            {repos.length > 1 && (
              <button
                type="button"
                className={`changes-branch-row${viewMode === 'all' ? ' is-selected' : ''}`}
                onClick={() => {
                  setViewMode('all')
                  setRepoSheetOpen(false)
                }}
              >
                <div className="ui-row-main">
                  <div className="ui-row-title">All repositories</div>
                  <div className="ui-row-sub">
                    {repos.length} repositories in {project?.name ?? 'project'}
                  </div>
                </div>
                <span className={`changes-radio${viewMode === 'all' ? ' is-checked' : ''}`} aria-hidden="true">
                  {viewMode === 'all' && <Check size={14} strokeWidth={3} />}
                </span>
              </button>
            )}

            <div className="changes-sheet-heading">{project?.name ?? 'Repositories'}</div>

            {sheetRepos.map((repo) => {
              const title = repoDisplayName(repo.name, project?.name)
              const isSelected = viewMode === 'repo' && activeRepo?.name === repo.name
              const dirtyCount = repo.files.length
              return (
                <button
                  key={repo.name}
                  type="button"
                  className={`changes-branch-row${isSelected ? ' is-selected' : ''}`}
                  onClick={() => selectRepo(repo.name)}
                >
                  <div className="ui-row-main">
                    <div className="ui-row-title truncate">{title}</div>
                    <div className="ui-row-sub truncate">
                      {repo.branch || 'HEAD'}
                      {dirtyCount > 0 ? ` · ${dirtyCount} changed` : ' · clean'}
                    </div>
                  </div>
                  <span className={`changes-radio${isSelected ? ' is-checked' : ''}`} aria-hidden="true">
                    {isSelected && <Check size={14} strokeWidth={3} />}
                  </span>
                </button>
              )
            })}
          </div>
        </Sheet>
      )}
    </main>
  )
}
