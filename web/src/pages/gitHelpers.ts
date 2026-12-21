export type RepoAction =
  | 'sync'
  | 'fetch'
  | 'pull'
  | 'push'
  | 'stage'
  | 'unstage'
  | 'discard'
  | 'stash-push'
  | 'stash-pop'
  | 'checkout'
  | 'commit'
  | 'message'

export type RepoStatusState =
  | { kind: 'idle'; notice?: string }
  | { kind: 'busy'; action: RepoAction }
  | { kind: 'error'; message: string }

export const statusBadges: Record<string, string> = {
  modified: 'M',
  added: 'A',
  deleted: 'D',
  renamed: 'R',
  copied: 'C',
  untracked: '?',
  conflicted: '!',
}

export const statusLabels: Record<string, string> = {
  modified: 'Modified',
  added: 'Added',
  deleted: 'Deleted',
  renamed: 'Renamed',
  copied: 'Copied',
  untracked: 'Untracked',
  conflicted: 'Conflicted',
}

export function splitFilePath(path: string): { fileName: string; folder: string } {
  const slash = path.lastIndexOf('/')
  if (slash < 0) return { fileName: path, folder: '' }
  return {
    fileName: path.slice(slash + 1),
    folder: path.slice(0, slash),
  }
}

export function repoDisplayName(repoName: string, projectName?: string): string {
  if (repoName === '.') return projectName || 'Root repository'
  return repoName
}

export function repoDomId(repoName: string): string {
  return `repo-${encodeURIComponent(repoName)}`
}

const lastChangesProjectKey = 'ducorin.changes.lastProject'

export function readLastChangesProject(): string | null {
  try {
    return window.localStorage.getItem(lastChangesProjectKey)
  } catch {
    return null
  }
}

export function writeLastChangesProject(projectId: string): void {
  try {
    window.localStorage.setItem(lastChangesProjectKey, projectId)
  } catch {
    // Ignore storage errors in private or restricted contexts.
  }
}

export function shortAgo(iso: string): string {
  const seconds = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000)
  if (seconds < 60) return 'now'
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m`
  if (seconds < 86400) return `${Math.floor(seconds / 3600)}h`
  if (seconds < 86400 * 7) return `${Math.floor(seconds / 86400)}d`
  return new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })
}
