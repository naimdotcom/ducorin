import { Check, GitBranch, Loader2, Plus, Search } from 'lucide-react'
import { useState } from 'react'
import { apiPost, errorMessage, useApi } from '../api'
import Sheet from '../chat/Sheet'
import { formatAgo } from '../format'
import type { GitBranchesResponse, GitOutputResult } from '../types'

type Props = {
  projectId: string
  repoName: string
  reloadTick: number
  onClose: () => void
  onSwitched: (output: string) => void
}

export default function BranchSheet({ projectId, repoName, reloadTick, onClose, onSwitched }: Props) {
  const encodedProject = encodeURIComponent(projectId)
  const branches = useApi<GitBranchesResponse>(
    `/api/projects/${encodedProject}/git/branches?repo=${encodeURIComponent(repoName)}&_r=${reloadTick}`,
  )
  const [query, setQuery] = useState('')
  const [creating, setCreating] = useState(false)
  const [newBranchName, setNewBranchName] = useState('')
  const [busyBranch, setBusyBranch] = useState<string | null>(null)
  const [checkoutError, setCheckoutError] = useState<string>()

  const trimmedQuery = query.trim().toLowerCase()
  const localBranches = (branches.data?.local ?? []).filter((branch) =>
    branch.name.toLowerCase().includes(trimmedQuery),
  )
  const remoteBranches = (branches.data?.remote ?? []).filter((branch) =>
    branch.name.toLowerCase().includes(trimmedQuery),
  )
  const busy = busyBranch !== null

  const checkoutBranch = async (branch: string, create = false) => {
    const trimmed = branch.trim()
    if (!trimmed || busy) return
    setBusyBranch(trimmed)
    setCheckoutError(undefined)
    try {
      const result = await apiPost<GitOutputResult>(`/api/projects/${encodedProject}/git/checkout`, {
        repo: repoName,
        branch: trimmed,
        create: create || undefined,
      })
      onSwitched(result.output || `Switched to ${trimmed}`)
      onClose()
    } catch (caught) {
      setCheckoutError(errorMessage(caught))
    } finally {
      setBusyBranch(null)
    }
  }

  const openCreateForm = () => {
    setNewBranchName(query.trim())
    setCheckoutError(undefined)
    setCreating(true)
  }

  return (
    <Sheet title="Switch branch" onClose={() => !busy && onClose()}>
      <div className="changes-sheet-stack">
        <div className="changes-search-wrap">
          <Search size={16} strokeWidth={1.75} className="changes-search-icon" aria-hidden="true" />
          <input
            type="search"
            className="changes-search-input"
            placeholder="Filter branches…"
            aria-label="Filter branches"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            disabled={busy}
          />
        </div>

        {!creating ? (
          <button
            type="button"
            className="sheet-option changes-create-branch-row"
            onClick={openCreateForm}
            disabled={busy}
            aria-label="Create new branch"
          >
            <Plus size={18} strokeWidth={1.75} aria-hidden="true" />
            <span className="sheet-option-text">
              <span className="sheet-option-label">Create new branch</span>
              {query.trim() && <span className="sheet-option-description">Named “{query.trim()}”</span>}
            </span>
          </button>
        ) : (
          <form
            className="changes-create-branch-form"
            onSubmit={(event) => {
              event.preventDefault()
              void checkoutBranch(newBranchName, true)
            }}
          >
            <input
              type="text"
              className="changes-text-input"
              placeholder="New branch name"
              aria-label="New branch name"
              value={newBranchName}
              onChange={(event) => setNewBranchName(event.target.value)}
              disabled={busy}
              autoFocus
            />
            <div className="changes-confirm-actions">
              <button
                type="button"
                className="secondary-button"
                onClick={() => setCreating(false)}
                disabled={busy}
              >
                Cancel
              </button>
              <button
                type="submit"
                className="primary-button"
                disabled={busy || !newBranchName.trim()}
                aria-label="Create and switch to branch"
              >
                {busy && busyBranch === newBranchName.trim() ? (
                  <>
                    <Loader2 size={15} className="changes-spin" aria-hidden="true" />
                    <span>Creating…</span>
                  </>
                ) : (
                  <span>Create</span>
                )}
              </button>
            </div>
          </form>
        )}

        {checkoutError && <p className="form-error">{checkoutError}</p>}
        {branches.error && <p className="form-error">{branches.error.message}</p>}
        {branches.loading && !branches.data && <p className="hint changes-sheet-note">Loading branches…</p>}

        {branches.data && (
          <>
            {branches.data.detached && (
              <p className="hint changes-sheet-note">HEAD is detached at {branches.data.current || 'commit'}.</p>
            )}

            <div className="changes-branch-section">
              <h3 className="changes-sheet-heading">Local</h3>
              {localBranches.length === 0 ? (
                <p className="hint changes-sheet-note">No matching local branches.</p>
              ) : (
                localBranches.map((branch) => {
                  const isBusy = busyBranch === branch.name
                  const syncSummary = [
                    branch.behind > 0 ? `↓${branch.behind}` : '',
                    branch.ahead > 0 ? `↑${branch.ahead}` : '',
                  ]
                    .filter(Boolean)
                    .join(' ')
                  const description = [
                    syncSummary,
                    branch.subject,
                    branch.date ? formatAgo(branch.date) : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')

                  return (
                    <button
                      key={branch.name}
                      type="button"
                      className={`sheet-option${branch.current ? ' sheet-option-selected' : ''}`}
                      onClick={() => void checkoutBranch(branch.name)}
                      disabled={busy || branch.current}
                      aria-label={`Switch to local branch ${branch.name}${branch.current ? ' (current)' : ''}`}
                    >
                      <GitBranch size={16} strokeWidth={1.75} className="changes-branch-icon" aria-hidden="true" />
                      <span className="sheet-option-text">
                        <span className="sheet-option-label changes-mono">{branch.name}</span>
                        {description && <span className="sheet-option-description">{description}</span>}
                      </span>
                      {isBusy ? (
                        <Loader2 size={16} className="changes-spin" aria-hidden="true" />
                      ) : (
                        branch.current && <Check size={16} className="sheet-option-check" aria-hidden="true" />
                      )}
                    </button>
                  )
                })
              )}
            </div>

            {remoteBranches.length > 0 && (
              <div className="changes-branch-section">
                <h3 className="changes-sheet-heading">Remote</h3>
                {remoteBranches.map((branch) => {
                  const isBusy = busyBranch === branch.name
                  return (
                    <button
                      key={branch.name}
                      type="button"
                      className="sheet-option"
                      onClick={() => void checkoutBranch(branch.name)}
                      disabled={busy}
                      aria-label={`Track remote branch ${branch.name}`}
                    >
                      <GitBranch size={16} strokeWidth={1.75} className="changes-branch-icon" aria-hidden="true" />
                      <span className="sheet-option-text">
                        <span className="sheet-option-label changes-mono">{branch.name}</span>
                      </span>
                      {isBusy && <Loader2 size={16} className="changes-spin" aria-hidden="true" />}
                    </button>
                  )
                })}
              </div>
            )}
          </>
        )}
      </div>
    </Sheet>
  )
}
