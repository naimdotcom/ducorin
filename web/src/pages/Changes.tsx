import {
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  FolderGit2,
  GitBranch,
  RefreshCw,
  Sparkles,
} from 'lucide-react'
import { useState } from 'react'
import { Link } from 'wouter'
import { apiPost, errorMessage, useApi } from '../api'
import '../chat/chat.css'
import Diff from '../chat/Diff'
import Sheet from '../chat/Sheet'
import DrawerButton from '../components/DrawerButton'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import { ChangesSkeleton } from '../components/Skeleton'
import type { Hunk, Project } from '../types'
import './changes.css'

type GitFileStatus = {
  path: string
  oldPath?: string
  status: string
  staged: boolean
  unstaged: boolean
  added: number
  removed: number
  binary?: boolean
}

type GitRepoStatus = {
  name: string
  branch: string
  ahead: number
  behind: number
  files: GitFileStatus[]
}

type GitStatus = {
  repos: GitRepoStatus[]
}

type GitFileDiff = {
  path: string
  status: string
  hunks?: Hunk[]
  summary?: string
  binary?: boolean
  tooLarge?: boolean
  added: number
  removed: number
}

type GitCommitResult = {
  output: string
}

type GitMessageResult = {
  message: string
}

const statusBadges: Record<string, string> = {
  modified: 'M',
  added: 'A',
  deleted: 'D',
  renamed: 'R',
  copied: 'C',
  untracked: '?',
  conflicted: '!',
}

function splitFilePath(path: string): { fileName: string; folder: string } {
  const slash = path.lastIndexOf('/')
  if (slash < 0) return { fileName: path, folder: '' }
  return {
    fileName: path.slice(slash + 1),
    folder: path.slice(0, slash),
  }
}

function repoDisplayName(repoName: string, projectName?: string): string {
  if (repoName === '.') return projectName || 'Root repository'
  return repoName
}

export default function Changes({ projectId }: { projectId: string }) {
  const encodedProject = encodeURIComponent(projectId)
  const status = useApi<GitStatus>(`/api/projects/${encodedProject}/git/status`)
  const projects = useApi<Project[]>('/api/projects')
  const project = projects.data?.find((each) => each.id === projectId)
  const [reloadTick, setReloadTick] = useState(0)

  const refresh = () => {
    status.reload()
    setReloadTick((tick) => tick + 1)
  }

  const repos = status.data?.repos ?? []

  return (
    <main className="page">
      <header className="page-header">
        <DrawerButton />
        <IconLink href={`/p/${encodedProject}`} label="Sessions">
          <ChevronLeft size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <h1 className="truncate">{project?.name ?? 'Changes'}</h1>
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
          {repos.map((repo) => (
            <RepoCard
              key={repo.name}
              projectId={projectId}
              projectName={project?.name}
              repo={repo}
              reloadTick={reloadTick}
              onCommitted={status.reload}
            />
          ))}
        </div>
      )}
    </main>
  )
}

type RepoCardProps = {
  projectId: string
  projectName?: string
  repo: GitRepoStatus
  reloadTick: number
  onCommitted: () => void
}

function RepoCard({ projectId, projectName, repo, reloadTick, onCommitted }: RepoCardProps) {
  const encodedProject = encodeURIComponent(projectId)
  const files = repo.files
  const isClean = files.length === 0

  const [expanded, setExpanded] = useState(() => !isClean)
  const [expandedFile, setExpandedFile] = useState<string | null>(null)
  const [selected, setSelected] = useState<Record<string, boolean>>({})
  const [message, setMessage] = useState('')
  const [generating, setGenerating] = useState(false)
  const [generateError, setGenerateError] = useState<string>()
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [committing, setCommitting] = useState(false)
  const [commitError, setCommitError] = useState<string>()
  const [commitSuccess, setCommitSuccess] = useState<string>()

  const diffUrl =
    expanded && expandedFile
      ? `/api/projects/${encodedProject}/git/diff?repo=${encodeURIComponent(repo.name)}&path=${encodeURIComponent(expandedFile)}&_r=${reloadTick}`
      : null
  const diff = useApi<GitFileDiff>(diffUrl)

  const selectedFiles = files.filter((file) => selected[file.path]).map((file) => file.path)
  const allSelected = files.length > 0 && selectedFiles.length === files.length
  const trimmedMessage = message.trim()
  const title = repoDisplayName(repo.name, projectName)

  const toggleSelect = (path: string) => {
    setSelected((prev) => ({ ...prev, [path]: !prev[path] }))
    setCommitError(undefined)
    setCommitSuccess(undefined)
    setGenerateError(undefined)
  }

  const toggleSelectAll = () => {
    if (allSelected) {
      setSelected({})
    } else {
      const next: Record<string, boolean> = {}
      for (const file of files) next[file.path] = true
      setSelected(next)
    }
    setCommitError(undefined)
    setCommitSuccess(undefined)
    setGenerateError(undefined)
  }

  const toggleExpandFile = (path: string) => {
    setExpandedFile((current) => (current === path ? null : path))
  }

  const suggestMessage = async () => {
    // With nothing ticked, the message covers every change, and ticking them shows what Commit will take.
    if (selectedFiles.length === 0) toggleSelectAll()
    const messageFiles = selectedFiles.length > 0 ? selectedFiles : files.map((file) => file.path)
    setGenerating(true)
    setGenerateError(undefined)
    setCommitError(undefined)
    try {
      const result = await apiPost<GitMessageResult>(`/api/projects/${encodedProject}/git/message`, {
        repo: repo.name,
        files: messageFiles,
      })
      setMessage(result.message)
    } catch (caught) {
      setGenerateError(errorMessage(caught))
    } finally {
      setGenerating(false)
    }
  }

  const performCommit = async () => {
    setCommitting(true)
    setCommitError(undefined)
    setCommitSuccess(undefined)
    try {
      const result = await apiPost<GitCommitResult>(`/api/projects/${encodedProject}/git/commit`, {
        repo: repo.name,
        message: trimmedMessage,
        files: selectedFiles,
      })
      setConfirmOpen(false)
      setMessage('')
      setSelected({})
      if (expandedFile && selectedFiles.includes(expandedFile)) {
        setExpandedFile(null)
      }
      setCommitSuccess(result.output || 'Committed.')
      onCommitted()
    } catch (caught) {
      setCommitError(errorMessage(caught))
    } finally {
      setCommitting(false)
    }
  }

  return (
    <section className={`changes-repo-card${isClean ? ' is-clean' : ''}`} aria-label={title}>
      <button
        type="button"
        className="changes-repo-header"
        aria-expanded={expanded}
        onClick={() => setExpanded((value) => !value)}
      >
        <div className="changes-repo-heading">
          <div className="changes-repo-title-row">
            <span className="changes-repo-name truncate">{title}</span>
          </div>
          <div className="changes-repo-meta">
            <span className="changes-branch-pill">
              <GitBranch size={13} strokeWidth={1.75} aria-hidden="true" />
              <span>{repo.branch || 'HEAD'}</span>
            </span>
            {(repo.ahead > 0 || repo.behind > 0) && (
              <span className="changes-ab">
                {repo.ahead > 0 && <span>↑{repo.ahead}</span>}
                {repo.behind > 0 && <span>↓{repo.behind}</span>}
              </span>
            )}
          </div>
        </div>
        <div className="changes-repo-side">
          {isClean ? (
            <span className="changes-count-badge is-clean">
              <CheckCircle2 size={13} strokeWidth={2} aria-hidden="true" />
              <span>Clean</span>
            </span>
          ) : (
            <span className="changes-count-badge">
              {files.length} {files.length === 1 ? 'change' : 'changes'}
            </span>
          )}
          <span className="changes-chevron" aria-hidden="true">
            {expanded ? <ChevronDown size={16} /> : <ChevronRight size={16} />}
          </span>
        </div>
      </button>

      {commitSuccess && <p className="form-success changes-repo-feedback">{commitSuccess}</p>}

      {expanded && (
        <div className="changes-repo-body">
          {isClean ? (
            <p className="hint changes-clean-note">Working tree is clean with no uncommitted changes.</p>
          ) : (
            <>
              <div className="changes-toolbar">
                <span className="hint">
                  {selectedFiles.length} of {files.length} selected
                </span>
                <button type="button" className="secondary-button changes-select-all" onClick={toggleSelectAll}>
                  {allSelected ? 'Deselect all' : 'Select all'}
                </button>
              </div>

              <ul className="changes-files">
                {files.map((file) => {
                  const isExpanded = expandedFile === file.path
                  const badge = statusBadges[file.status] ?? '?'
                  const { fileName, folder } = splitFilePath(file.path)
                  return (
                    <li key={file.path} className="changes-file">
                      <div className="changes-file-row">
                        <label className="changes-check-wrap" aria-label={`Select ${file.path}`}>
                          <input
                            type="checkbox"
                            checked={Boolean(selected[file.path])}
                            onChange={() => toggleSelect(file.path)}
                          />
                        </label>
                        <button
                          type="button"
                          className="changes-file-toggle"
                          aria-expanded={isExpanded}
                          onClick={() => toggleExpandFile(file.path)}
                        >
                          <span className={`changes-status-badge changes-status-${file.status}`} title={file.status}>
                            {badge}
                          </span>
                          <span className="changes-file-main">
                            <span className="changes-file-name">{fileName}</span>
                            {folder && <span className="changes-file-folder">{folder}</span>}
                            {file.oldPath && <span className="changes-file-old">from {file.oldPath}</span>}
                          </span>
                          <span className="changes-file-stats">
                            {file.binary ? (
                              <span className="hint">binary</span>
                            ) : (
                              <>
                                {file.added > 0 && <span className="added-count">+{file.added}</span>}
                                {file.removed > 0 && <span className="removed-count">-{file.removed}</span>}
                              </>
                            )}
                          </span>
                          <span className="changes-chevron" aria-hidden="true">
                            {isExpanded ? <ChevronDown size={16} /> : <ChevronRight size={16} />}
                          </span>
                        </button>
                      </div>
                      {isExpanded && (
                        <div className="changes-diff-wrap">
                          {diff.loading && !diff.data && <p className="changes-summary">Loading diff…</p>}
                          {diff.error && <p className="form-error">{diff.error.message}</p>}
                          {diff.data && diff.data.path === file.path && (
                            <>
                              {diff.data.summary && <p className="changes-summary">{diff.data.summary}</p>}
                              {diff.data.hunks && diff.data.hunks.length > 0 && <Diff hunks={diff.data.hunks} />}
                            </>
                          )}
                        </div>
                      )}
                    </li>
                  )
                })}
              </ul>

              <div className="changes-commit-box" aria-label={`Commit changes in ${title}`}>
                <div className="changes-message-row">
                  <textarea
                    className="changes-commit-input"
                    rows={6}
                    placeholder="Commit message"
                    aria-label={`Commit message for ${title}`}
                    value={message}
                    onChange={(event) => setMessage(event.target.value)}
                  />
                  <button
                    type="button"
                    className="secondary-button changes-write-button"
                    disabled={generating || committing}
                    onClick={suggestMessage}
                    title="Draft a commit message with Claude"
                  >
                    <Sparkles size={15} strokeWidth={1.75} aria-hidden="true" />
                    <span>{generating ? 'Writing…' : 'Write message'}</span>
                  </button>
                </div>
                {generateError && <pre className="changes-error-box">{generateError}</pre>}
                {commitError && !confirmOpen && <pre className="changes-error-box">{commitError}</pre>}
                <div className="changes-commit-actions">
                  <span className="hint">
                    {selectedFiles.length} {selectedFiles.length === 1 ? 'file' : 'files'} selected
                  </span>
                  <button
                    type="button"
                    className="primary-button"
                    disabled={selectedFiles.length === 0 || !trimmedMessage || committing}
                    onClick={() => {
                      setCommitError(undefined)
                      setConfirmOpen(true)
                    }}
                  >
                    Commit ({selectedFiles.length})
                  </button>
                </div>
              </div>
            </>
          )}
        </div>
      )}

      {confirmOpen && (
        <Sheet title="Confirm commit" onClose={() => !committing && setConfirmOpen(false)}>
          <div className="changes-confirm-body">
            <p className="hint">
              Commit {selectedFiles.length} {selectedFiles.length === 1 ? 'file' : 'files'} in <strong>{title}</strong>?
            </p>
            <p className="changes-confirm-message">{trimmedMessage}</p>
            <ul className="changes-confirm-files">
              {selectedFiles.map((filePath) => (
                <li key={filePath}>{filePath}</li>
              ))}
            </ul>
            {commitError && <pre className="changes-error-box">{commitError}</pre>}
            <div className="changes-confirm-actions">
              <button
                type="button"
                className="secondary-button"
                disabled={committing}
                onClick={() => setConfirmOpen(false)}
              >
                Cancel
              </button>
              <button type="button" className="primary-button" disabled={committing} onClick={performCommit}>
                {committing ? 'Committing…' : 'Commit'}
              </button>
            </div>
          </div>
        </Sheet>
      )}
    </section>
  )
}
