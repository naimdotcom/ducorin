import { ChevronDown, ChevronRight } from 'lucide-react'
import { useState } from 'react'
import { useApi } from '../api'
import Sheet from '../chat/Sheet'
import { formatDate } from '../format'
import type { GitCommitDetail } from '../types'
import { splitFilePath, statusBadges } from './gitHelpers'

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
              <p className="hint changes-commit-detail-meta">
                {commit.author} · {formatDate(commit.date)}
              </p>
              <p className="changes-mono changes-commit-detail-hash">{commit.hash}</p>
              {commit.parents.length > 0 && (
                <p className="hint changes-commit-detail-parents">
                  Parents:{' '}
                  <span className="changes-mono">{commit.parents.map((parent) => parent.slice(0, 7)).join(', ')}</span>
                </p>
              )}
            </div>

            {commit.body.trim() && <pre className="changes-commit-detail-body">{commit.body.trim()}</pre>}

            <div className="changes-branch-section">
              <h4 className="changes-sheet-heading">Changed files ({commit.files.length})</h4>
              {commit.files.length === 0 ? (
                <p className="hint changes-sheet-note">No changed files in this commit.</p>
              ) : (
                <ul className="changes-commit-detail-files">
                  {commit.files.map((file) => {
                    const isOpen = expandedFile === file.path
                    const badge = statusBadges[file.status] ?? '?'
                    const { fileName, folder } = splitFilePath(file.path)
                    return (
                      <li key={file.path} className="changes-commit-detail-file">
                        <button
                          type="button"
                          className="changes-commit-detail-file-btn"
                          aria-expanded={isOpen}
                          aria-label={`Toggle stats for ${file.path}`}
                          onClick={() => setExpandedFile((current) => (current === file.path ? null : file.path))}
                        >
                          <span className={`changes-status-badge changes-status-${file.status}`} title={file.status}>
                            {badge}
                          </span>
                          <span className="changes-file-main">
                            <span className="changes-file-name">{fileName}</span>
                            {folder && <span className="changes-file-folder">{folder}</span>}
                          </span>
                          <span className="changes-chevron" aria-hidden="true">
                            {isOpen ? <ChevronDown size={16} /> : <ChevronRight size={16} />}
                          </span>
                        </button>
                        {isOpen && (
                          <div className="changes-commit-file-stats">
                            <span className="changes-mono changes-commit-file-path">{file.path}</span>
                            <div className="changes-commit-file-numbers">
                              <span className="hint">{file.status}</span>
                              {file.binary ? (
                                <span className="hint">binary</span>
                              ) : (
                                <span className="changes-file-stats">
                                  <span className="added-count">+{file.added}</span>
                                  <span className="removed-count">-{file.removed}</span>
                                </span>
                              )}
                            </div>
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
