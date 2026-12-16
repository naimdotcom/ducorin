import type { SessionStatus } from './types'

// projectStatus is the most urgent status among a project's sessions.
export function projectStatus(sessions: Record<string, SessionStatus> | undefined, projectId: string): SessionStatus | undefined {
  let result: SessionStatus | undefined
  for (const [key, status] of Object.entries(sessions ?? {})) {
    if (!key.startsWith(projectId + '/')) continue
    if (status === 'needs_you') return status
    if (status === 'working') result = status
  }
  return result
}
