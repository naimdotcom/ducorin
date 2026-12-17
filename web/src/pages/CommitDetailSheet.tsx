import { useState } from 'react'
import { useApi } from '../api'
import Sheet from '../chat/Sheet'
import { formatDate } from '../format'
import type { GitCommitDetail } from '../types'
import { statusLabels } from './gitHelpers'

type Props = {
  projectId: string
  repoName: string
  commitHash: string
  onClose: () => void
}

export default function CommitDetailSheet({ projectId, repoName, commitHash, onClose }: Props) {
  const encodedProject = encodeURIComponent(projectId)
  const detail = useApi<GitCommitDetail>(
    `/api/projects/${encodedProject}/git/commit?repo=${encodeURIComponent(repoName)}&hash=${encodeURIComponent(commitHash)}`,
  )
  const [expandedFile, setExpandedFile] = useState<string | null>(null)

  const commit = detail.data

  return (
    <Sheet title={commit ? `Commit ${commit.hash.slice(0, 7)}` : `Commit ${commitHash.slice(0, 7)}`} onClose={onClose}>
      <div className="changes-sheet-stack">
        {detail.error && <p className="form-error">{detail.error.message}</p>}
        {detail.loading && !commit && <p className="hint changes-sheet-note">Loading commit details…</p>}

        {commit && (
          <>
            <div className="changes-commit-detail-head">
              <h3 className="changes-commit-detail-subject">{commit.subject}</h3>
              <p className="changes-commit-detail-meta">
                <span className="changes-mono">{commit.hash.slice(0, 7)}</span> · {commit.author} · {formatDate(commit.date)}
              </p>
              {commit.parents.length > 0 && (
                <p className="hint changes-commit-detail-parents">
                  Parents:{' '}
                  <span className="changes-mono">{commit.parents.map((parent) => parent.slice(0, 7)).join(', ')}</span>
                </p>
              )}
            </div>

            {commit.body.trim() && <pre className="changes-commit-detail-body">{commit.body.trim()}</pre>}

            <div className="changes-branch-section">
              <h4 className="changes-sheet-heading">
                {commit.files.length} {commit.files.length === 1 ? 'file' : 'files'} changed
              </h4>
              {commit.files.length === 0 ? (
                <p className="hint changes-sheet-note">No changed files in this commit.</p>
              ) : (
                <ul className="changes-commit-detail-files">
                  {commit.files.map((file) => {
                    const isOpen = expandedFile === file.path
                    return (
                      <li key={file.path} className="changes-commit-detail-file">
                        <button
                          type="button"
                          className="changes-commit-detail-file-btn"
                          aria-expanded={isOpen}
                          aria-label={`Toggle stats for ${file.path}`}
                          onClick={() => setExpandedFile((current) => (current === file.path ? null : file.path))}
                        >
                          <span className="changes-commit-detail-file-path truncate">{file.path}</span>
                          <span className="changes-file-stats">
                            {file.binary ? (
                              <span className="hint">binary</span>
                            ) : file.status === 'added' ? (
                              <span className="added-count">+{file.added} new</span>
                            ) : (
                              <>
                                <span className="added-count">+{file.added}</span>{' '}
                                <span className="removed-count">−{file.removed}</span>
                              </>
                            )}
                          </span>
                        </button>
                        {isOpen && (
                          <div className="changes-commit-file-stats">
                            <span className="changes-mono changes-commit-file-path">{file.path}</span>
                            <span className="hint">{statusLabels[file.status] ?? file.status}</span>
                          </div>
                        )}
                      </li>
                    )
                  })}
                </ul>
              )}
            </div>
          </>
        )}
      </div>
    </Sheet>
  )
}
