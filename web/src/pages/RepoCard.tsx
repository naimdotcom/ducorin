import {
  Archive,
  ArchiveRestore,
  ArrowDownUp,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Download,
  Ellipsis,
  GitBranch,
  Loader2,
  Minus,
  Plus,
  RefreshCw,
  Sparkles,
  Undo2,
  Upload,
} from 'lucide-react'
import { useState } from 'react'
import { apiPost, errorMessage, useApi } from '../api'
import Diff from '../chat/Diff'
import Sheet from '../chat/Sheet'
import type {
  GitFileDiff,
  GitFileStatus,
  GitMessageResult,
  GitOutputResult,
  GitRepoStatus,
} from '../types'
import BranchSheet from './BranchSheet'
import CommitGraph from './CommitGraph'
import {
  repoDisplayName,
  repoDomId,
  splitFilePath,
  statusBadges,
  type RepoAction,
  type RepoStatusState,
} from './gitHelpers'

type Props = {
  projectId: string
  projectName?: string
  repo: GitRepoStatus
  reloadTick: number
  expandSignal: number
  onRefresh: () => void
}

type DiffTarget = {
  path: string
  section: 'staged' | 'unstaged'
}

export default function RepoCard({
  projectId,
  projectName,
  repo,
  reloadTick,
  expandSignal,
  onRefresh,
}: Props) {
  const encodedProject = encodeURIComponent(projectId)
  const files = repo.files
  const isClean = files.length === 0
  const stagedFiles = files.filter((file) => file.staged)
  const unstagedFiles = files.filter((file) => file.unstaged)

  const [expanded, setExpanded] = useState(() => !isClean)
  const [prevExpandSignal, setPrevExpandSignal] = useState(expandSignal)
  const [expandedDiff, setExpandedDiff] = useState<DiffTarget | null>(null)
  const [selected, setSelected] = useState<Record<string, boolean>>({})
  const [message, setMessage] = useState('')
  const [statusState, setStatusState] = useState<RepoStatusState>({ kind: 'idle' })

  const [branchSheetOpen, setBranchSheetOpen] = useState(false)
  const [moreSheetOpen, setMoreSheetOpen] = useState(false)
  const [commitConfirmOpen, setCommitConfirmOpen] = useState(false)
  const [discardTarget, setDiscardTarget] = useState<string | null>(null)

  if (expandSignal !== prevExpandSignal) {
    setPrevExpandSignal(expandSignal)
    setExpanded(true)
  }

  const diffUrl =
    expanded && expandedDiff
      ? `/api/projects/${encodedProject}/git/diff?repo=${encodeURIComponent(repo.name)}&path=${encodeURIComponent(expandedDiff.path)}&_r=${reloadTick}`
      : null
  const diff = useApi<GitFileDiff>(diffUrl)

  const busy = statusState.kind === 'busy'
  const busyAction = statusState.kind === 'busy' ? statusState.action : null
  const selectedFiles = files.filter((file) => selected[file.path]).map((file) => file.path)
  const allSelected = files.length > 0 && selectedFiles.length === files.length
  const trimmedMessage = message.trim()
  const title = repoDisplayName(repo.name, projectName)

  const clearFeedback = () => {
    if (statusState.kind !== 'idle' || statusState.notice) {
      setStatusState({ kind: 'idle' })
    }
  }

  const runAction = async (action: RepoAction, task: () => Promise<string | undefined>): Promise<boolean> => {
    setStatusState({ kind: 'busy', action })
    try {
      const notice = await task()
      setStatusState({ kind: 'idle', notice })
      return true
    } catch (caught) {
      setStatusState({ kind: 'error', message: errorMessage(caught) })
      return false
    }
  }

  const toggleSelect = (path: string) => {
    setSelected((prev) => ({ ...prev, [path]: !prev[path] }))
    clearFeedback()
  }

  const toggleSelectAll = () => {
    if (allSelected) {
      setSelected({})
    } else {
      const next: Record<string, boolean> = {}
      for (const file of files) next[file.path] = true
      setSelected(next)
    }
    clearFeedback()
  }

  const toggleExpandFile = (path: string, section: 'staged' | 'unstaged') => {
    setExpandedDiff((current) =>
      current && current.path === path && current.section === section ? null : { path, section },
    )
  }

  const performSync = () => {
    if (!repo.hasRemote && !repo.upstream) return
    void runAction('sync', async () => {
      if (!repo.upstream) {
        const result = await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/sync`, {
          repo: repo.name,
          action: 'push',
        })
        onRefresh()
        return result.output || 'Branch published.'
      }
      if (repo.behind > 0 && repo.ahead > 0) {
        await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/sync`, {
          repo: repo.name,
          action: 'pull',
        })
        const pushResult = await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/sync`, {
          repo: repo.name,
          action: 'push',
        })
        onRefresh()
        return pushResult.output || 'Synced changes.'
      }
      const action = repo.behind > 0 ? 'pull' : repo.ahead > 0 ? 'push' : 'fetch'
      const result = await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/sync`, {
        repo: repo.name,
        action,
      })
      onRefresh()
      return result.output || (action === 'fetch' ? 'Fetched.' : action === 'pull' ? 'Pulled.' : 'Pushed.')
    })
  }

  const performSingleSync = (action: 'fetch' | 'pull' | 'push') => {
    setMoreSheetOpen(false)
    void runAction(action, async () => {
      const result = await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/sync`, {
        repo: repo.name,
        action,
      })
      onRefresh()
      return result.output || `${action[0].toUpperCase()}${action.slice(1)} complete.`
    })
  }

  const performStash = (action: 'push' | 'pop') => {
    setMoreSheetOpen(false)
    void runAction(action === 'push' ? 'stash-push' : 'stash-pop', async () => {
      const result = await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/stash`, {
        repo: repo.name,
        action,
      })
      onRefresh()
      return result.output || (action === 'push' ? 'Stashed changes.' : 'Popped stash.')
    })
  }

  const performStage = (targetFiles: string[], stage: boolean) => {
    if (targetFiles.length === 0) return
    const endpoint = stage ? 'stage' : 'unstage'
    void runAction(endpoint, async () => {
      const result = await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/${endpoint}`, {
        repo: repo.name,
        files: targetFiles,
      })
      onRefresh()
      return result.output || undefined
    })
  }

  const performDiscard = async () => {
    if (!discardTarget) return
    const target = discardTarget
    const ok = await runAction('discard', async () => {
      const result = await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/discard`, {
        repo: repo.name,
        files: [target],
      })
      if (expandedDiff?.path === target) setExpandedDiff(null)
      setSelected((prev) => {
        const next = { ...prev }
        delete next[target]
        return next
      })
      onRefresh()
      return result.output || `Discarded ${target}.`
    })
    if (ok) setDiscardTarget(null)
  }

  const suggestMessage = () => {
    if (selectedFiles.length === 0) toggleSelectAll()
    const messageFiles = selectedFiles.length > 0 ? selectedFiles : files.map((file) => file.path)
    void runAction('message', async () => {
      const result = await apiPost<GitMessageResult>(`/api/projects/${encodedProject}/git/message`, {
        repo: repo.name,
        files: messageFiles,
      })
      setMessage(result.message)
      return undefined
    })
  }

  const performCommit = async () => {
    const ok = await runAction('commit', async () => {
      const result = await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/commit`, {
        repo: repo.name,
        message: trimmedMessage,
        files: selectedFiles,
      })
      setMessage('')
      setSelected({})
      if (expandedDiff && selectedFiles.includes(expandedDiff.path)) {
        setExpandedDiff(null)
      }
      onRefresh()
      return result.output || 'Committed.'
    })
    if (ok) setCommitConfirmOpen(false)
  }

  const renderSyncLabel = () => {
    if (!repo.hasRemote && !repo.upstream) return <span>No remote</span>
    if (!repo.upstream) return <span>Publish branch</span>
    if (repo.behind > 0 || repo.ahead > 0) {
      return (
        <>
          <span>Sync Changes</span>
          <span className="changes-ab">
            {repo.behind > 0 && <span>↓{repo.behind}</span>}
            {repo.ahead > 0 && <span>↑{repo.ahead}</span>}
          </span>
        </>
      )
    }
    return <span>Fetch</span>
  }

  const renderFileRow = (file: GitFileStatus, section: 'staged' | 'unstaged') => {
    const isExpanded = expandedDiff?.path === file.path && expandedDiff.section === section
    const badge = statusBadges[file.status] ?? '?'
    const { fileName, folder } = splitFilePath(file.path)
    return (
      <li key={`${section}:${file.path}`} className="changes-file">
        <div className="changes-file-row">
          <label className="changes-check-wrap" aria-label={`Select ${file.path}`}>
            <input
              type="checkbox"
              checked={Boolean(selected[file.path])}
              disabled={busy}
              onChange={() => toggleSelect(file.path)}
            />
          </label>
          <button
            type="button"
            className="changes-file-toggle"
            aria-expanded={isExpanded}
            onClick={() => toggleExpandFile(file.path, section)}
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

          <div className="changes-file-actions">
            {section === 'staged' ? (
              <button
                type="button"
                className="changes-file-action-btn"
                disabled={busy}
                onClick={() => performStage([file.path], false)}
                aria-label={`Unstage ${file.path}`}
                title="Unstage"
              >
                {busyAction === 'unstage' ? (
                  <Loader2 size={15} className="changes-spin" aria-hidden="true" />
                ) : (
                  <Minus size={15} strokeWidth={2} aria-hidden="true" />
                )}
              </button>
            ) : (
              <>
                <button
                  type="button"
                  className="changes-file-action-btn is-danger"
                  disabled={busy}
                  onClick={() => {
                    clearFeedback()
                    setDiscardTarget(file.path)
                  }}
                  aria-label={`Discard changes in ${file.path}`}
                  title="Discard changes"
                >
                  <Undo2 size={15} strokeWidth={1.75} aria-hidden="true" />
                </button>
                <button
                  type="button"
                  className="changes-file-action-btn"
                  disabled={busy}
                  onClick={() => performStage([file.path], true)}
                  aria-label={`Stage ${file.path}`}
                  title="Stage"
                >
                  {busyAction === 'stage' ? (
                    <Loader2 size={15} className="changes-spin" aria-hidden="true" />
                  ) : (
                    <Plus size={15} strokeWidth={2} aria-hidden="true" />
                  )}
                </button>
              </>
            )}
          </div>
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
  }

  return (
    <section id={repoDomId(repo.name)} className={`changes-repo-card${isClean ? ' is-clean' : ''}`} aria-label={title}>
      <div className="changes-repo-header">
        <button
          type="button"
          className="changes-repo-toggle"
          aria-expanded={expanded}
          aria-label={`Toggle ${title}`}
          onClick={() => setExpanded((value) => !value)}
        >
          <span className="changes-repo-name truncate">{title}</span>
          <span className="changes-repo-side">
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
          </span>
        </button>

        <div className="changes-repo-controls">
          <button
            type="button"
            className="changes-branch-chip"
            disabled={busy}
            onClick={() => {
              clearFeedback()
              setBranchSheetOpen(true)
            }}
            aria-label={`Switch branch in ${title} (current: ${repo.branch || 'HEAD'})`}
          >
            <GitBranch size={13} strokeWidth={1.75} aria-hidden="true" />
            <span className="truncate">{repo.branch || 'HEAD'}</span>
            <ChevronDown size={12} aria-hidden="true" />
          </button>

          <button
            type="button"
            className="secondary-button changes-sync-button"
            disabled={busy || (!repo.hasRemote && !repo.upstream)}
            onClick={performSync}
            aria-label={`Sync ${title}`}
          >
            {busyAction === 'sync' ? (
              <Loader2 size={14} className="changes-spin" aria-hidden="true" />
            ) : !repo.upstream ? (
              <Upload size={14} strokeWidth={1.75} aria-hidden="true" />
            ) : (
              <ArrowDownUp size={14} strokeWidth={1.75} aria-hidden="true" />
            )}
            {renderSyncLabel()}
          </button>

          <button
            type="button"
            className="icon-button changes-more-button"
            disabled={busy}
            onClick={() => {
              clearFeedback()
              setMoreSheetOpen(true)
            }}
            aria-label={`More git actions for ${title}`}
            title="More git actions"
          >
            <Ellipsis size={17} strokeWidth={1.75} aria-hidden="true" />
          </button>
        </div>
      </div>

      {statusState.kind === 'error' && (
        <p className="form-error changes-repo-feedback">{statusState.message}</p>
      )}
      {statusState.kind === 'idle' && statusState.notice && (
        <p className="form-success changes-repo-feedback">{statusState.notice}</p>
      )}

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
                <button
                  type="button"
                  className="secondary-button changes-select-all"
                  disabled={busy}
                  onClick={toggleSelectAll}
                >
                  {allSelected ? 'Deselect all' : 'Select all'}
                </button>
              </div>

              {stagedFiles.length > 0 && (
                <div className="changes-group">
                  <div className="changes-group-header">
                    <span className="changes-group-title">
                      Staged <span className="changes-section-count">{stagedFiles.length}</span>
                    </span>
                    <button
                      type="button"
                      className="secondary-button changes-group-action"
                      disabled={busy}
                      onClick={() => performStage(stagedFiles.map((file) => file.path), false)}
                      aria-label={`Unstage all files in ${title}`}
                    >
                      {busyAction === 'unstage' && <Loader2 size={13} className="changes-spin" aria-hidden="true" />}
                      <span>Unstage all</span>
                    </button>
                  </div>
                  <ul className="changes-files">{stagedFiles.map((file) => renderFileRow(file, 'staged'))}</ul>
                </div>
              )}

              {unstagedFiles.length > 0 && (
                <div className="changes-group">
                  <div className="changes-group-header">
                    <span className="changes-group-title">
                      Changes <span className="changes-section-count">{unstagedFiles.length}</span>
                    </span>
                    <button
                      type="button"
                      className="secondary-button changes-group-action"
                      disabled={busy}
                      onClick={() => performStage(unstagedFiles.map((file) => file.path), true)}
                      aria-label={`Stage all files in ${title}`}
                    >
                      {busyAction === 'stage' && <Loader2 size={13} className="changes-spin" aria-hidden="true" />}
                      <span>Stage all</span>
                    </button>
                  </div>
                  <ul className="changes-files">{unstagedFiles.map((file) => renderFileRow(file, 'unstaged'))}</ul>
                </div>
              )}

              <div className="changes-commit-box" aria-label={`Commit changes in ${title}`}>
                <div className="changes-message-row">
                  <textarea
                    className="changes-commit-input"
                    rows={4}
                    placeholder="Commit message"
                    aria-label={`Commit message for ${title}`}
                    value={message}
                    disabled={busy}
                    onChange={(event) => setMessage(event.target.value)}
                  />
                  <button
                    type="button"
                    className="secondary-button changes-write-button"
                    disabled={busy}
                    onClick={suggestMessage}
                    title="Draft a commit message with Claude"
                    aria-label={`Write commit message for ${title}`}
                  >
                    {busyAction === 'message' ? (
                      <Loader2 size={15} className="changes-spin" aria-hidden="true" />
                    ) : (
                      <Sparkles size={15} strokeWidth={1.75} aria-hidden="true" />
                    )}
                    <span>{busyAction === 'message' ? 'Writing…' : 'Write message'}</span>
                  </button>
                </div>
                <div className="changes-commit-actions">
                  <span className="hint">
                    {selectedFiles.length} {selectedFiles.length === 1 ? 'file' : 'files'} selected
                  </span>
                  <button
                    type="button"
                    className="primary-button"
                    disabled={selectedFiles.length === 0 || !trimmedMessage || busy}
                    onClick={() => {
                      clearFeedback()
                      setCommitConfirmOpen(true)
                    }}
                  >
                    {busyAction === 'commit' ? (
                      <>
                        <Loader2 size={15} className="changes-spin" aria-hidden="true" />
                        <span>Committing…</span>
                      </>
                    ) : (
                      <span>Commit ({selectedFiles.length})</span>
                    )}
                  </button>
                </div>
              </div>
            </>
          )}

          <CommitGraph projectId={projectId} repoName={repo.name} reloadTick={reloadTick} />
        </div>
      )}

      {branchSheetOpen && (
        <BranchSheet
          projectId={projectId}
          repoName={repo.name}
          reloadTick={reloadTick}
          onClose={() => setBranchSheetOpen(false)}
          onSwitched={(output) => {
            setStatusState({ kind: 'idle', notice: output })
            onRefresh()
          }}
        />
      )}

      {moreSheetOpen && (
        <Sheet title={`Actions · ${title}`} onClose={() => !busy && setMoreSheetOpen(false)}>
          <div className="changes-sheet-stack">
            <button
              type="button"
              className="sheet-option"
              disabled={busy || !repo.hasRemote}
              onClick={() => performSingleSync('fetch')}
            >
              <RefreshCw size={17} strokeWidth={1.75} aria-hidden="true" />
              <span className="sheet-option-text">
                <span className="sheet-option-label">Fetch</span>
                <span className="sheet-option-description">Fetch all remotes and prune deleted branches</span>
              </span>
            </button>
            <button
              type="button"
              className="sheet-option"
              disabled={busy || !repo.upstream}
              onClick={() => performSingleSync('pull')}
            >
              <Download size={17} strokeWidth={1.75} aria-hidden="true" />
              <span className="sheet-option-text">
                <span className="sheet-option-label">Pull</span>
                <span className="sheet-option-description">Fast-forward pull from {repo.upstream || 'upstream'}</span>
              </span>
            </button>
            <button
              type="button"
              className="sheet-option"
              disabled={busy || !repo.hasRemote}
              onClick={() => performSingleSync('push')}
            >
              <Upload size={17} strokeWidth={1.75} aria-hidden="true" />
              <span className="sheet-option-text">
                <span className="sheet-option-label">{repo.upstream ? 'Push' : 'Push (set upstream)'}</span>
                <span className="sheet-option-description">
                  {repo.upstream ? `Push commits to ${repo.upstream}` : 'Push and track remote branch'}
                </span>
              </span>
            </button>
            <button
              type="button"
              className="sheet-option"
              disabled={busy || isClean}
              onClick={() => performStash('push')}
            >
              <Archive size={17} strokeWidth={1.75} aria-hidden="true" />
              <span className="sheet-option-text">
                <span className="sheet-option-label">Stash changes</span>
                <span className="sheet-option-description">
                  {isClean ? 'No changes to stash' : 'Save working tree and untracked files to stash'}
                </span>
              </span>
            </button>
            <button
              type="button"
              className="sheet-option"
              disabled={busy || repo.stashCount === 0}
              onClick={() => performStash('pop')}
            >
              <ArchiveRestore size={17} strokeWidth={1.75} aria-hidden="true" />
              <span className="sheet-option-text">
                <span className="sheet-option-label">Pop stash ({repo.stashCount})</span>
                <span className="sheet-option-description">
                  {repo.stashCount === 0 ? 'Stash is empty' : 'Apply and remove the latest stash entry'}
                </span>
              </span>
            </button>
          </div>
        </Sheet>
      )}

      {discardTarget && (
        <Sheet title="Discard changes" onClose={() => !busy && setDiscardTarget(null)}>
          <div className="changes-confirm-body">
            <p className="hint">
              Discard all changes in <strong className="changes-mono">{discardTarget}</strong>? This cannot be undone.
            </p>
            {statusState.kind === 'error' && <p className="form-error">{statusState.message}</p>}
            <div className="changes-confirm-actions">
              <button
                type="button"
                className="secondary-button"
                disabled={busy}
                onClick={() => setDiscardTarget(null)}
              >
                Cancel
              </button>
              <button
                type="button"
                className="primary-button changes-danger-button"
                disabled={busy}
                onClick={() => void performDiscard()}
              >
                {busyAction === 'discard' ? (
                  <>
                    <Loader2 size={15} className="changes-spin" aria-hidden="true" />
                    <span>Discarding…</span>
                  </>
                ) : (
                  <span>Discard</span>
                )}
              </button>
            </div>
          </div>
        </Sheet>
      )}

      {commitConfirmOpen && (
        <Sheet title="Confirm commit" onClose={() => !busy && setCommitConfirmOpen(false)}>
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
            {statusState.kind === 'error' && <p className="form-error">{statusState.message}</p>}
            <div className="changes-confirm-actions">
              <button
                type="button"
                className="secondary-button"
                disabled={busy}
                onClick={() => setCommitConfirmOpen(false)}
              >
                Cancel
              </button>
              <button
                type="button"
                className="primary-button"
                disabled={busy}
                onClick={() => void performCommit()}
              >
                {busyAction === 'commit' ? (
                  <>
                    <Loader2 size={15} className="changes-spin" aria-hidden="true" />
                    <span>Committing…</span>
                  </>
                ) : (
                  <span>Commit</span>
                )}
              </button>
            </div>
          </div>
        </Sheet>
      )}
    </section>
  )
}
