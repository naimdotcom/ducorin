import { Check, Loader2, Plus, Search } from 'lucide-react'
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

  const currentBranch = branches.data?.current || 'HEAD'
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
    <Sheet title="Branches" onClose={() => !busy && onClose()}>
      <div className="changes-sheet-stack">
        <div className="changes-search-wrap">
          <Search size={18} strokeWidth={1.8} className="changes-search-icon" aria-hidden="true" />
          <input
            type="search"
            className="changes-search-input"
            placeholder="Find or create branch"
            aria-label="Find or create branch"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            disabled={busy}
          />
        </div>

        {checkoutError && <p className="form-error changes-sheet-note">{checkoutError}</p>}
        {branches.error && <p className="form-error changes-sheet-note">{branches.error.message}</p>}
        {branches.loading && !branches.data && <p className="hint changes-sheet-note">Loading branches…</p>}

        {branches.data && (
          <>
            {branches.data.detached && (
              <p className="hint changes-sheet-note">HEAD is detached at {currentBranch}.</p>
            )}

            <div className="changes-branch-section">
              {localBranches.length === 0 ? (
                <p className="hint changes-sheet-note">No matching local branches.</p>
              ) : (
                localBranches.map((branch) => {
                  const isBusy = busyBranch === branch.name
                  const subtitleParts: string[] = []
                  if (branch.current) {
                    subtitleParts.push('current')
                    if (branch.ahead > 0) subtitleParts.push(`${branch.ahead} ahead`)
                    if (branch.behind > 0) subtitleParts.push(`${branch.behind} behind`)
                  } else if (branch.upstream) {
                    subtitleParts.push(branch.upstream)
                  } else {
                    if (branch.ahead > 0) subtitleParts.push(`${branch.ahead} ahead`)
                    if (branch.behind > 0) subtitleParts.push(`${branch.behind} behind`)
                    if (branch.date) subtitleParts.push(formatAgo(branch.date))
                  }
                  const subtitle = subtitleParts.join(' · ')

                  return (
                    <button
                      key={branch.name}
                      type="button"
                      className={`changes-branch-row${branch.current ? ' is-selected' : ''}`}
                      onClick={() => void checkoutBranch(branch.name)}
                      disabled={busy || branch.current}
                      aria-label={`Switch to local branch ${branch.name}${branch.current ? ' (current)' : ''}`}
                    >
                      <div className="ui-row-main">
                        <div className="ui-row-title truncate">{branch.name}</div>
                        {subtitle && <div className="ui-row-sub truncate">{subtitle}</div>}
                      </div>
                      {isBusy ? (
                        <Loader2 size={18} className="changes-spin" aria-hidden="true" />
                      ) : (
                        <span
                          className={`changes-radio${branch.current ? ' is-checked' : ''}`}
                          aria-hidden="true"
                        >
                          {branch.current && <Check size={14} strokeWidth={3} />}
                        </span>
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
                      className="changes-branch-row"
                      onClick={() => void checkoutBranch(branch.name)}
                      disabled={busy}
                      aria-label={`Track remote branch ${branch.name}`}
                    >
                      <div className="ui-row-main">
                        <div className="ui-row-title truncate">{branch.name}</div>
                        <div className="ui-row-sub">remote</div>
                      </div>
                      {isBusy ? (
                        <Loader2 size={18} className="changes-spin" aria-hidden="true" />
                      ) : (
                        <span className="changes-radio" aria-hidden="true" />
                      )}
                    </button>
                  )
                })}
              </div>
            )}

            {!creating ? (
              <button
                type="button"
                className="changes-new-branch-btn"
                onClick={openCreateForm}
                disabled={busy}
              >
                <Plus size={18} strokeWidth={2.2} aria-hidden="true" />
                <span>
                  {query.trim()
                    ? `New branch “${query.trim()}” from ${currentBranch}`
                    : `New branch from ${currentBranch}`}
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
                    className="btn btn-secondary btn-sm"
                    onClick={() => setCreating(false)}
                    disabled={busy}
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    className="btn btn-primary btn-sm"
                    disabled={busy || !newBranchName.trim()}
                    aria-label="Create and switch to branch"
                  >
                    {busy && busyBranch === newBranchName.trim() ? (
                      <>
                        <Loader2 size={15} className="changes-spin" aria-hidden="true" />
                        <span>Creating…</span>
                      </>
                    ) : (
                      <span>Create branch</span>
                    )}
                  </button>
                </div>
              </form>
            )}
          </>
        )}
      </div>
    </Sheet>
  )
}
