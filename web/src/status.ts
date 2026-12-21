import type { Attention, PermissionRequest, SessionStatus } from './types'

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

function questionCount(request: PermissionRequest): number {
  if (request.toolName !== 'AskUserQuestion') return 1
  const questions = request.toolInput?.questions
  return Array.isArray(questions) && questions.length > 0 ? questions.length : 1
}

export function projectNeedsYouCount(
  permissions: PermissionRequest[] | undefined,
  projectId: string,
  agentFilter?: string,
): number {
  if (!permissions) return 0
  let count = 0
  for (const request of permissions) {
    if (request.project === projectId && (!agentFilter || request.agent === agentFilter)) {
      count += 1
    }
  }
  return count
}

export function sessionNeedsYouCount(
  permissions: PermissionRequest[] | undefined,
  projectId: string,
  sessionId: string,
): number {
  if (!permissions) return 0
  let count = 0
  for (const request of permissions) {
    if (request.project === projectId && request.session === sessionId) {
      count += questionCount(request)
    }
  }
  return count
}

export function workingAgentIds(attention: Attention | undefined): Set<string> {
  const result = new Set<string>()
  if (!attention) return result
  for (const [key, status] of Object.entries(attention.sessions)) {
    if (status !== 'working') continue
    const agent = attention.runs[key]?.agent
    if (agent) result.add(agent)
    else if (attention.ducorin[key]) result.add('claude')
  }
  return result
}

export function projectStatusForAgent(
  attention: Attention | undefined,
  projectId: string,
  agentFilter: string | undefined,
): SessionStatus | undefined {
  if (!agentFilter) return projectStatus(attention?.sessions, projectId)
  if (projectNeedsYouCount(attention?.permissions, projectId, agentFilter) > 0) return 'needs_you'
  const prefix = projectId + '/'
  for (const [key, status] of Object.entries(attention?.sessions ?? {})) {
    if (!key.startsWith(prefix) || status !== 'working') continue
    const agent = attention?.runs[key]?.agent || (attention?.ducorin[key] ? 'claude' : undefined)
    if (agent === agentFilter) return 'working'
  }
  return undefined
}

export function waitingBreakdown(permissions: PermissionRequest[]): string {
  let commands = 0
  let questions = 0
  let other = 0
  for (const request of permissions) {
    if (request.toolName === 'Bash') commands += 1
    else if (request.toolName === 'AskUserQuestion') questions += 1
    else other += 1
  }
  const parts: string[] = []
  if (commands > 0) parts.push(`${commands} ${commands === 1 ? 'command' : 'commands'}`)
  if (questions > 0) parts.push(`${questions} ${questions === 1 ? 'question set' : 'question sets'}`)
  if (other > 0) parts.push(`${other} ${other === 1 ? 'approval' : 'approvals'}`)
  return parts.join(' · ')
}
