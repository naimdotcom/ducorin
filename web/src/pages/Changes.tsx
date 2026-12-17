import { Check, ChevronLeft, Folder, FolderGit2, GitBranch, RefreshCw, Search } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'wouter'
import { useApi } from '../api'
import '../chat/chat.css'
import Sheet from '../chat/Sheet'
import DrawerButton from '../components/DrawerButton'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import { ChangesSkeleton } from '../components/Skeleton'
import type { GitStatus, Project } from '../types'
import RepoCard from './RepoCard'
import { repoDisplayName } from './gitHelpers'
import './changes.css'

type RepoFilter = 'all' | 'changed' | 'behind'

export default function Changes({ projectId }: { projectId: string }) {
  const encodedProject = encodeURIComponent(projectId)
  const status = useApi<GitStatus>(`/api/projects/${encodedProject}/git/status`)
  const projects = useApi<Project[]>('/api/projects')
  const project = projects.data?.find((each) => each.id === projectId)
  const [reloadTick, setReloadTick] = useState(0)
  const [selectedRepo, setSelectedRepo] = useState<string | null>(null)
  const [viewMode, setViewMode] = useState<'repo' | 'all'>('repo')
  const [repoFilter, setRepoFilter] = useState<RepoFilter>('all')
  const [repoSheetOpen, setRepoSheetOpen] = useState(false)
  const [repoQuery, setRepoQuery] = useState('')
  const [expandSignals, setExpandSignals] = useState<Record<string, number>>({})

  const refresh = () => {
    status.reload()
    setReloadTick((tick) => tick + 1)
  }

  const repos = status.data?.repos ?? []
  const activeRepo =
    repos.find((each) => each.name === selectedRepo) ??
    repos.find((each) => each.files.length > 0) ??
    repos[0]

  const totalChangedFiles = repos.reduce((sum, repo) => sum + repo.files.length, 0)
  const changedRepoCount = repos.filter((repo) => repo.files.length > 0).length
  const behindRepoCount = repos.filter((repo) => repo.behind > 0).length

  const selectRepo = (repoName: string) => {
    setSelectedRepo(repoName)
    setViewMode('repo')
    setRepoSheetOpen(false)
    setExpandSignals((prev) => ({ ...prev, [repoName]: (prev[repoName] ?? 0) + 1 }))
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

  return (
    <main className="page changes-page">
      <header className="changes-topbar">
        <DrawerButton />
        <IconLink href={`/p/${encodedProject}`} label="Sessions">
          <ChevronLeft size={22} strokeWidth={1.8} aria-hidden="true" />
        </IconLink>
        <div className="changes-topbar-title">
          <h1 className="truncate">{viewMode === 'all' ? 'Git' : (project?.name ?? 'Changes')}</h1>
          <div className="changes-topbar-sub truncate">
            {viewMode === 'all'
              ? `${repos.length} ${repos.length === 1 ? 'repository' : 'repositories'}`
              : totalChangedFiles > 0
                ? `${totalChangedFiles} changed ${totalChangedFiles === 1 ? 'file' : 'files'}`
                : (project?.path ?? 'Working tree clean')}
          </div>
        </div>
        <button
          type="button"
          className="icon-button"
          onClick={refresh}
          aria-label="Refresh git status"
          title="Refresh git status"
        >
          <RefreshCw size={20} strokeWidth={1.8} aria-hidden="true" />
        </button>
      </header>

      {status.error && <p className="form-error changes-state-pad">{status.error.message}</p>}
      {!status.data && !status.error && (
        <div className="changes-state-pad">
          <ChangesSkeleton />
        </div>
      )}

      {status.data && repos.length === 0 && (
        <div className="changes-state-pad">
          <EmptyState
            icon={<FolderGit2 size={22} strokeWidth={1.75} />}
            description="No git repositories found in this project folder."
            action={
              <Link className="secondary-button" href={`/p/${encodedProject}`}>
                Back to chats
              </Link>
            }
          />
        </div>
      )}

      {status.data && repos.length > 0 && (
        <div className="changes-content">
          {repos.length > 1 && (
            <div className="changes-repo-pills" role="navigation" aria-label="Repositories">
              <button
                type="button"
                className={`changes-all-pill${viewMode === 'all' ? ' is-active' : ''}`}
                onClick={() => {
                  setRepoQuery('')
                  setRepoSheetOpen(true)
                }}
                aria-label="All repositories"
              >
                <Folder size={16} strokeWidth={1.8} aria-hidden="true" />
                <span>All {repos.length}</span>
              </button>
              {repos.map((repo) => {
                const title = repoDisplayName(repo.name, project?.name)
                const isSelected = viewMode === 'repo' && activeRepo?.name === repo.name
                const dirtyCount = repo.files.length
                return (
                  <button
                    key={repo.name}
                    type="button"
                    className={`changes-repo-pill${isSelected ? ' is-active' : ''}`}
                    onClick={() => selectRepo(repo.name)}
                    aria-pressed={isSelected}
                  >
                    <span className="truncate">{title}</span>
                    {dirtyCount > 0 && <span className="changes-pill-badge">{dirtyCount}</span>}
                  </button>
                )
              })}
            </div>
          )}

          {viewMode === 'all' && repos.length > 1 ? (
            <div className="changes-all-view">
              <div className="changes-segmented" role="tablist" aria-label="Filter repositories">
                <button
                  type="button"
                  role="tab"
                  aria-selected={repoFilter === 'all'}
                  className={`changes-segment${repoFilter === 'all' ? ' is-active' : ''}`}
                  onClick={() => setRepoFilter('all')}
                >
                  All {repos.length}
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={repoFilter === 'changed'}
                  className={`changes-segment${repoFilter === 'changed' ? ' is-active' : ''}`}
                  onClick={() => setRepoFilter('changed')}
                >
                  Changed {changedRepoCount}
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={repoFilter === 'behind'}
                  className={`changes-segment${repoFilter === 'behind' ? ' is-active' : ''}`}
                  onClick={() => setRepoFilter('behind')}
                >
                  Behind {behindRepoCount}
                </button>
              </div>

              <div className="changes-overview-header">
                {project?.name ?? 'Repositories'} · {filteredOverviewRepos.length} repos
              </div>

              <ul className="changes-overview-list">
                {filteredOverviewRepos.map((repo) => {
                  const title = repoDisplayName(repo.name, project?.name)
                  const dirtyCount = repo.files.length
                  return (
                    <li key={repo.name}>
                      <button
                        type="button"
                        className="changes-overview-row"
                        onClick={() => selectRepo(repo.name)}
                      >
                        <GitBranch size={20} strokeWidth={1.8} className="changes-overview-icon" aria-hidden="true" />
                        <div className="changes-overview-main">
                          <div className="changes-overview-name truncate">{title}</div>
                          <div className="changes-overview-meta truncate">
                            {repo.branch || 'HEAD'}
                            {repo.ahead > 0 ? ` ↑${repo.ahead}` : ''}
                            {repo.behind > 0 ? ` ↓${repo.behind}` : ''}
                            {project?.path ? ` · ${project.path}` : ''}
                          </div>
                        </div>
                        {dirtyCount > 0 ? (
                          <span className="changes-status-pill is-changed">{dirtyCount} changed</span>
                        ) : repo.behind > 0 ? (
                          <span className="changes-status-pill is-behind">Behind</span>
                        ) : (
                          <span className="changes-status-pill is-clean">Clean</span>
                        )}
                      </button>
                    </li>
                  )
                })}
              </ul>
            </div>
          ) : (
            activeRepo && (
              <RepoCard
                key={activeRepo.name}
                projectId={projectId}
                projectName={project?.name}
                projectPath={project?.path}
                repo={activeRepo}
                reloadTick={reloadTick}
                expandSignal={expandSignals[activeRepo.name] ?? 0}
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
                className={`changes-repo-sheet-row${viewMode === 'all' ? ' is-selected' : ''}`}
                onClick={() => {
                  setViewMode('all')
                  setRepoSheetOpen(false)
                }}
              >
                <div className="changes-repo-sheet-main">
                  <div className="changes-repo-sheet-name">All repositories</div>
                  <div className="changes-repo-sheet-sub">{repos.length} repositories in {project?.name ?? 'project'}</div>
                </div>
                <span className={`changes-radio${viewMode === 'all' ? ' is-checked' : ''}`}>
                  {viewMode === 'all' && <Check size={14} strokeWidth={2.8} aria-hidden="true" />}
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
                  className={`changes-repo-sheet-row${isSelected ? ' is-selected' : ''}`}
                  onClick={() => selectRepo(repo.name)}
                >
                  <div className="changes-repo-sheet-main">
                    <div className="changes-repo-sheet-name truncate">{title}</div>
                    <div className="changes-repo-sheet-sub truncate">
                      {repo.branch || 'HEAD'}
                      {project?.path ? ` · ${project.path}` : ''}
                    </div>
                  </div>
                  {dirtyCount > 0 && <span className="changes-pill-badge is-orange">{dirtyCount}</span>}
                  <span className={`changes-radio${isSelected ? ' is-checked' : ''}`}>
                    {isSelected && <Check size={14} strokeWidth={2.8} aria-hidden="true" />}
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
