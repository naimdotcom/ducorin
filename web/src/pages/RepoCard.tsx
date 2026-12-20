import {
  Archive,
  ArchiveRestore,
  ArrowDown,
  ArrowDownUp,
  Check,
  ChevronDown,
  ChevronLeft,
  FolderGit2,
  GitBranch,
  Loader2,
  Minus,
  Plus,
  RefreshCw,
  Sparkles,
  Undo2,
  Upload,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { createPortal } from 'react-dom'
import { apiPost, errorMessage, useApi } from '../api'
import Sheet from '../chat/Sheet'
import { useAgents } from '../chat/useAgent'
import type {
  CommitMessageSettings,
  GitFileDiff,
  GitFileStatus,
  GitMessageResult,
  GitOutputResult,
  GitRepoStatus,
  Hunk,
} from '../types'
import BranchSheet from './BranchSheet'
import CommitGraph from './CommitGraph'
import {
  repoDisplayName,
  repoDomId,
  splitFilePath,
  type RepoAction,
  type RepoStatusState,
} from './gitHelpers'

type Props = {
  projectId: string
  projectName?: string
  repo: GitRepoStatus
  repoCount: number
  reloadTick: number
  moreSignal: number
  onOpenRepoPicker: () => void
  onRefresh: () => void
}

function NumberedDiff({ hunks }: { hunks: Hunk[] }) {
  return (
    <div className="changes-diff-lines">
      {hunks.map((hunk, hunkIndex) => {
        let oldLine = hunk.oldStart
        let newLine = hunk.newStart
        return (
          <div key={hunkIndex} className="changes-diff-hunk">
            {hunkIndex > 0 && <div className="changes-diff-gap">⋯</div>}
            {hunk.lines.map((rawLine, lineIndex) => {
              const marker = rawLine[0]
              const isAdded = marker === '+'
              const isRemoved = marker === '-'
              const lineNum = isAdded ? newLine : oldLine
              if (isAdded) {
                newLine += 1
              } else if (isRemoved) {
                oldLine += 1
              } else {
                oldLine += 1
                newLine += 1
              }
              const rowClass = [
                'changes-diff-line',
                isAdded ? 'is-added' : isRemoved ? 'is-removed' : '',
              ]
                .filter(Boolean)
                .join(' ')
              return (
                <div key={lineIndex} className={rowClass}>
                  <span className="changes-diff-ln" aria-hidden="true">
                    {lineNum}
                  </span>
                  <span className="changes-diff-marker" aria-hidden="true">
                    {isAdded ? '+' : isRemoved ? '−' : ' '}
                  </span>
                  <span className="changes-diff-code">{rawLine.slice(1) || ' '}</span>
                </div>
              )
            })}
          </div>
        )
      })}
    </div>
  )
}

export default function RepoCard({
  projectId,
  projectName,
  repo,
  repoCount,
  reloadTick,
  moreSignal,
  onOpenRepoPicker,
  onRefresh,
}: Props) {
  const agents = useAgents().data
  const commitMsgSettings = useApi<CommitMessageSettings>('/api/git/commit-message-settings')
  const configuredAgentId = commitMsgSettings.data?.agent ?? ''
  const readyCommitAgents = (agents ?? []).filter(
    (agent) =>
      agent.state === 'ready' &&
      (agent.features.commitMessages || agent.protocol === 'claude' || agent.protocol === 'acp'),
  )
  const canWriteMessage = configuredAgentId
    ? readyCommitAgents.some((agent) => agent.id === configuredAgentId)
    : readyCommitAgents.length > 0
  const encodedProject = encodeURIComponent(projectId)
  const files = repo.files
  const isClean = files.length === 0
  const stagedFiles = files.filter((file) => file.staged)
  const unstagedFiles = files.filter((file) => file.unstaged)

  const [selectedOverride, setSelectedOverride] = useState<Record<string, boolean> | null>(null)
  const [message, setMessage] = useState('')
  const [statusState, setStatusState] = useState<RepoStatusState>({ kind: 'idle' })

  const [diffFilePath, setDiffFilePath] = useState<string | null>(null)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [branchSheetOpen, setBranchSheetOpen] = useState(false)
  const [moreSheetOpen, setMoreSheetOpen] = useState(false)
  const [commitSheetOpen, setCommitSheetOpen] = useState(false)
  const [discardTarget, setDiscardTarget] = useState<string | null>(null)
  const [prevMoreSignal, setPrevMoreSignal] = useState(moreSignal)

  if (moreSignal !== prevMoreSignal) {
    setPrevMoreSignal(moreSignal)
    if (moreSignal > 0) setMoreSheetOpen(true)
  }

  const diffFile = diffFilePath ? files.find((file) => file.path === diffFilePath) : undefined
  const diffUrl = diffFilePath
    ? `/api/projects/${encodedProject}/git/diff?repo=${encodeURIComponent(repo.name)}&path=${encodeURIComponent(diffFilePath)}&_r=${reloadTick}`
    : null
  const diff = useApi<GitFileDiff>(diffUrl)

  useEffect(() => {
    if (!diffFilePath || discardTarget) return
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setDiffFilePath(null)
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [diffFilePath, discardTarget])

  const selectedMap: Record<string, boolean> =
    selectedOverride ?? Object.fromEntries(files.filter((file) => file.staged).map((file) => [file.path, true]))

  const busy = statusState.kind === 'busy'
  const busyAction = statusState.kind === 'busy' ? statusState.action : null
  const selectedFiles = files.filter((file) => selectedMap[file.path]).map((file) => file.path)
  const allSelected = files.length > 0 && selectedFiles.length === files.length
  const trimmedMessage = message.trim()
  const title = repoDisplayName(repo.name, projectName)
  const commitCountLabel = `${selectedFiles.length} ${selectedFiles.length === 1 ? 'file' : 'files'}`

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
    setSelectedOverride({ ...selectedMap, [path]: !selectedMap[path] })
    clearFeedback()
  }

  const toggleSelectAll = () => {
    if (allSelected) {
      setSelectedOverride({})
    } else {
      const next: Record<string, boolean> = {}
      for (const file of files) next[file.path] = true
      setSelectedOverride(next)
    }
    clearFeedback()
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
      if (diffFilePath === target) setDiffFilePath(null)
      const next = { ...selectedMap }
      delete next[target]
      setSelectedOverride(next)
      onRefresh()
      return result.output || `Discarded ${target}.`
    })
    if (ok) setDiscardTarget(null)
  }

  const suggestMessage = () => {
    const messageFiles =
      selectedFiles.length > 0
        ? selectedFiles
        : stagedFiles.length > 0
          ? stagedFiles.map((file) => file.path)
          : files.map((file) => file.path)
    void runAction('message', async () => {
      const result = await apiPost<GitMessageResult>(`/api/projects/${encodedProject}/git/message`, {
        repo: repo.name,
        files: messageFiles,
      })
      setMessage(result.message)
      return undefined
    })
  }

  const performCommit = async (andPush: boolean) => {
    const ok = await runAction(andPush ? 'push' : 'commit', async () => {
      const commitResult = await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/commit`, {
        repo: repo.name,
        message: trimmedMessage,
        files: selectedFiles,
      })
      if (andPush) {
        const pushResult = await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/sync`, {
          repo: repo.name,
          action: 'push',
        })
        setMessage('')
        setSelectedOverride(null)
        if (diffFilePath && selectedFiles.includes(diffFilePath)) setDiffFilePath(null)
        onRefresh()
        return pushResult.output || 'Committed and pushed.'
      }
      setMessage('')
      setSelectedOverride(null)
      if (diffFilePath && selectedFiles.includes(diffFilePath)) setDiffFilePath(null)
      onRefresh()
      return commitResult.output || 'Committed.'
    })
    if (ok) setCommitSheetOpen(false)
  }

  const renderSyncLabel = () => {
    if (!repo.hasRemote && !repo.upstream) return <span>No remote</span>
    if (!repo.upstream) return <span>Publish</span>
    if (repo.behind > 0 && repo.ahead > 0) return <span>Sync ↓{repo.behind} ↑{repo.ahead}</span>
    if (repo.behind > 0) return <span>Pull ↓{repo.behind}</span>
    if (repo.ahead > 0) return <span>Push ↑{repo.ahead}</span>
    return <span>Fetch</span>
  }

  const renderFileRow = (file: GitFileStatus) => {
    const { fileName, folder } = splitFilePath(file.path)
    const isChecked = Boolean(selectedMap[file.path])
    const subParts = [folder || 'root']
    if (file.staged && file.unstaged) subParts.push('staged + modified')
    else if (file.staged) subParts.push('staged')
    else if (file.status === 'untracked') subParts.push('new')
    else if (file.status === 'deleted') subParts.push('deleted')
    else if (file.status === 'conflicted') subParts.push('conflicted')
    if (file.oldPath) subParts.push(`from ${file.oldPath}`)

    return (
      <li key={file.path} className="changes-file">
        <div className="changes-file-row">
          <button
            type="button"
            role="checkbox"
            aria-checked={isChecked}
            aria-label={`Select ${file.path}`}
            className={`changes-checkbox${isChecked ? ' is-checked' : ''}`}
            disabled={busy}
            onClick={() => toggleSelect(file.path)}
          >
            {isChecked && <Check size={14} strokeWidth={3} aria-hidden="true" />}
          </button>

          <button
            type="button"
            className="changes-file-open"
            onClick={() => {
              clearFeedback()
              setDiffFilePath(file.path)
            }}
          >
            <div className="changes-file-main">
              <div className="changes-file-name truncate">{fileName}</div>
              <div className="changes-file-sub truncate">{subParts.join(' · ')}</div>
            </div>
            <span className="changes-file-stats">
              {file.binary ? (
                <span className="hint">binary</span>
              ) : (
                <>
                  <span className="changes-plus">+{file.added}</span>
                  <span className="changes-minus">−{file.removed}</span>
                </>
              )}
            </span>
          </button>
        </div>
      </li>
    )
  }

  const diffParts = diffFilePath ? splitFilePath(diffFilePath) : null
  const diffAdded = diff?.data?.added ?? diffFile?.added ?? 0
  const diffRemoved = diff?.data?.removed ?? diffFile?.removed ?? 0
  const diffIsBinary = diff?.data?.binary ?? diffFile?.binary ?? false

  return (
    <section id={repoDomId(repo.name)} className="changes-repo-section" aria-label={title}>
      <div className="changes-scroll">
        <div className="changes-toolbar">
          <button
            type="button"
            className="chip chip-sm changes-toolbar-chip"
            disabled={busy}
            onClick={() => {
              clearFeedback()
              setBranchSheetOpen(true)
            }}
            aria-label={`Switch branch in ${title} (current: ${repo.branch || 'HEAD'})`}
          >
            <GitBranch size={14} strokeWidth={1.9} aria-hidden="true" />
            <span className="truncate">{repo.branch || 'HEAD'}</span>
            <ChevronDown size={13} strokeWidth={2} aria-hidden="true" />
          </button>

          <button
            type="button"
            className="chip chip-sm changes-toolbar-chip"
            disabled={busy || (!repo.hasRemote && !repo.upstream)}
            onClick={performSync}
            aria-label={`Sync ${title}`}
          >
            {busyAction === 'sync' ? (
              <Loader2 size={13} className="changes-spin" aria-hidden="true" />
            ) : !repo.upstream ? (
              <Upload size={13} strokeWidth={1.9} aria-hidden="true" />
            ) : repo.behind > 0 && repo.ahead > 0 ? (
              <ArrowDownUp size={13} strokeWidth={1.9} aria-hidden="true" />
            ) : repo.ahead > 0 ? (
              <Upload size={13} strokeWidth={1.9} aria-hidden="true" />
            ) : (
              <ArrowDown size={13} strokeWidth={2} aria-hidden="true" />
            )}
            {renderSyncLabel()}
          </button>

          <span className="changes-summary-count">
            {isClean
              ? 'Clean'
              : `${files.length} ${files.length === 1 ? 'file' : 'files'} · ${stagedFiles.length} staged`}
          </span>
        </div>

        {statusState.kind === 'error' && !commitSheetOpen && !discardTarget && (
          <p className="form-error changes-repo-feedback">{statusState.message}</p>
        )}
        {statusState.kind === 'idle' && statusState.notice && (
          <p className="form-success changes-repo-feedback">{statusState.notice}</p>
        )}

        {isClean ? (
          <div className="changes-clean-card">
            Working tree is clean with no uncommitted changes.
          </div>
        ) : (
          <>
            <div className="section-label changes-files-header">
              <span>Files</span>
              <button
                type="button"
                className="section-label-action"
                disabled={busy}
                onClick={toggleSelectAll}
              >
                {allSelected ? 'Deselect all' : 'Select all'}
              </button>
            </div>

            <ul className="changes-files-list">{files.map(renderFileRow)}</ul>
          </>
        )}
      </div>

      <footer className="changes-bottom-bar">
        <button
          type="button"
          className="btn btn-secondary changes-history-btn"
          onClick={() => setHistoryOpen(true)}
        >
          <GitBranch size={17} strokeWidth={1.9} aria-hidden="true" />
          <span>History</span>
        </button>
        {!isClean && (
          <button
            type="button"
            className="btn btn-primary changes-commit-btn"
            disabled={selectedFiles.length === 0 || busy}
            onClick={() => {
              clearFeedback()
              setCommitSheetOpen(true)
            }}
          >
            Commit {commitCountLabel}
          </button>
        )}
      </footer>

      {diffFilePath &&
        diffParts &&
        createPortal(
          <div className="changes-fullscreen" role="dialog" aria-modal="true" aria-label={diffParts.fileName}>
            <header className="changes-fullscreen-header">
              <button
                type="button"
                className="icon-button"
                onClick={() => setDiffFilePath(null)}
                aria-label="Back to changes"
              >
                <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
              </button>
              <div className="changes-fullscreen-head-main">
                <h2 className="changes-fullscreen-title truncate">{diffParts.fileName}</h2>
                <div className="changes-fullscreen-sub truncate">{diffParts.folder || 'root'}</div>
              </div>
              {!diffIsBinary && (
                <div className="changes-file-stats changes-diff-head-stats">
                  <span className="changes-plus">+{diffAdded}</span>
                  <span className="changes-minus">−{diffRemoved}</span>
                </div>
              )}
            </header>

            <div className="changes-fullscreen-body changes-diff-scroll">
              {diff.loading && !diff.data && <p className="hint changes-state-pad">Loading diff…</p>}
              {diff.error && <p className="form-error changes-state-pad">{diff.error.message}</p>}
              {diff.data && (
                <>
                  {diff.data.summary && <p className="hint changes-state-pad">{diff.data.summary}</p>}
                  {diff.data.hunks && diff.data.hunks.length > 0 ? (
                    <NumberedDiff hunks={diff.data.hunks} />
                  ) : (
                    !diff.data.summary && <p className="hint changes-state-pad">No line diff available.</p>
                  )}
                </>
              )}
            </div>

            <footer className="changes-fullscreen-footer">
              <button
                type="button"
                className="btn btn-secondary changes-diff-discard-btn"
                disabled={busy}
                onClick={() => {
                  clearFeedback()
                  setDiscardTarget(diffFilePath)
                }}
              >
                <Undo2 size={17} strokeWidth={1.9} aria-hidden="true" />
                <span>Discard</span>
              </button>
              {diffFile?.staged && !diffFile.unstaged ? (
                <button
                  type="button"
                  className="btn btn-primary changes-diff-stage-btn"
                  disabled={busy}
                  onClick={() => performStage([diffFilePath], false)}
                >
                  {busyAction === 'unstage' ? (
                    <Loader2 size={17} className="changes-spin" aria-hidden="true" />
                  ) : (
                    <Minus size={17} strokeWidth={2.2} aria-hidden="true" />
                  )}
                  <span>Unstage file</span>
                </button>
              ) : (
                <button
                  type="button"
                  className="btn btn-primary changes-diff-stage-btn"
                  disabled={busy}
                  onClick={() => performStage([diffFilePath], true)}
                >
                  {busyAction === 'stage' ? (
                    <Loader2 size={17} className="changes-spin" aria-hidden="true" />
                  ) : (
                    <Plus size={17} strokeWidth={2.2} aria-hidden="true" />
                  )}
                  <span>Stage file</span>
                </button>
              )}
            </footer>
          </div>,
          document.body,
        )}

      {historyOpen && (
        <CommitGraph
          projectId={projectId}
          repoName={repo.name}
          branch={repo.branch}
          reloadTick={reloadTick}
          onClose={() => setHistoryOpen(false)}
          onOpenBranches={() => setBranchSheetOpen(true)}
        />
      )}

      {commitSheetOpen && (
        <Sheet title={`Commit ${commitCountLabel}`} onClose={() => !busy && setCommitSheetOpen(false)}>
          <div className="changes-commit-sheet">
            <textarea
              className="changes-commit-textarea"
              rows={4}
              placeholder="Describe your changes…"
              aria-label={`Commit message for ${title}`}
              value={message}
              disabled={busy}
              autoFocus
              onChange={(event) => setMessage(event.target.value)}
            />

            <div className="changes-commit-meta-actions">
              {canWriteMessage && (
                <button
                  type="button"
                  className="btn btn-secondary changes-commit-meta-btn"
                  disabled={busy}
                  onClick={suggestMessage}
                >
                  {busyAction === 'message' ? (
                    <Loader2 size={17} className="changes-spin" aria-hidden="true" />
                  ) : (
                    <Sparkles size={17} strokeWidth={1.9} aria-hidden="true" />
                  )}
                  <span>{busyAction === 'message' ? 'Writing…' : 'Write message'}</span>
                </button>
              )}
              <button
                type="button"
                className="btn btn-secondary changes-commit-meta-btn"
                disabled={busy}
                onClick={() => setBranchSheetOpen(true)}
              >
                <GitBranch size={17} strokeWidth={1.9} aria-hidden="true" />
                <span className="truncate">{repo.branch || 'HEAD'}</span>
                <ChevronDown size={14} strokeWidth={2} aria-hidden="true" />
              </button>
            </div>

            {statusState.kind === 'error' && <p className="form-error">{statusState.message}</p>}

            <button
              type="button"
              className="btn btn-primary btn-block changes-commit-submit"
              disabled={!trimmedMessage || selectedFiles.length === 0 || busy}
              onClick={() => void performCommit(false)}
            >
              {busyAction === 'commit' ? (
                <>
                  <Loader2 size={17} className="changes-spin" aria-hidden="true" />
                  <span>Committing…</span>
                </>
              ) : (
                <span>Commit {commitCountLabel}</span>
              )}
            </button>

            <button
              type="button"
              className="changes-commit-push-link"
              disabled={!trimmedMessage || selectedFiles.length === 0 || busy || !repo.hasRemote}
              onClick={() => void performCommit(true)}
            >
              {busyAction === 'push' ? 'Committing and pushing…' : 'Commit and push'}
            </button>
          </div>
        </Sheet>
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
            {repoCount > 1 && (
              <button
                type="button"
                className="sheet-option"
                disabled={busy}
                onClick={() => {
                  setMoreSheetOpen(false)
                  onOpenRepoPicker()
                }}
              >
                <FolderGit2 size={17} strokeWidth={1.75} aria-hidden="true" />
                <span className="sheet-option-text">
                  <span className="sheet-option-label">Switch repository</span>
                  <span className="sheet-option-description">{repoCount} repositories in this project</span>
                </span>
              </button>
            )}
            <button
              type="button"
              className="sheet-option"
              disabled={busy}
              onClick={() => {
                setMoreSheetOpen(false)
                onRefresh()
              }}
            >
              <RefreshCw size={17} strokeWidth={1.75} aria-hidden="true" />
              <span className="sheet-option-text">
                <span className="sheet-option-label">Refresh status</span>
                <span className="sheet-option-description">Reload files, branch, and remote state</span>
              </span>
            </button>
            {unstagedFiles.length > 0 && (
              <button
                type="button"
                className="sheet-option"
                disabled={busy}
                onClick={() => {
                  setMoreSheetOpen(false)
                  performStage(unstagedFiles.map((file) => file.path), true)
                }}
              >
                <Plus size={17} strokeWidth={1.75} aria-hidden="true" />
                <span className="sheet-option-text">
                  <span className="sheet-option-label">Stage all ({unstagedFiles.length})</span>
                  <span className="sheet-option-description">Stage every changed file for commit</span>
                </span>
              </button>
            )}
            {stagedFiles.length > 0 && (
              <button
                type="button"
                className="sheet-option"
                disabled={busy}
                onClick={() => {
                  setMoreSheetOpen(false)
                  performStage(stagedFiles.map((file) => file.path), false)
                }}
              >
                <Minus size={17} strokeWidth={1.75} aria-hidden="true" />
                <span className="sheet-option-text">
                  <span className="sheet-option-label">Unstage all ({stagedFiles.length})</span>
                  <span className="sheet-option-description">Move all staged files back to unstaged</span>
                </span>
              </button>
            )}
            <button
              type="button"
              className="sheet-option"
              disabled={busy || !repo.hasRemote}
              onClick={() => performSingleSync('fetch')}
            >
              <ArrowDown size={17} strokeWidth={1.75} aria-hidden="true" />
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
              <ArrowDown size={17} strokeWidth={1.75} aria-hidden="true" />
              <span className="sheet-option-text">
                <span className="sheet-option-label">Pull</span>
                <span className="sheet-option-description">
                  Fast-forward pull from {repo.upstream || 'upstream'}
                </span>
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
                <span className="sheet-option-label">
                  {repo.upstream ? 'Push' : 'Push (set upstream)'}
                </span>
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
                className="btn btn-secondary"
                disabled={busy}
                onClick={() => setDiscardTarget(null)}
              >
                Cancel
              </button>
              <button
                type="button"
                className="btn btn-danger"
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
    </section>
  )
}
