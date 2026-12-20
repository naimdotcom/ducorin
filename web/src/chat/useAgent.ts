import { useApi } from '../api'
import type { Agent } from '../types'

// The server leaves out agent for chats made by the first one, Claude Code.
export const claudeAgentId = 'claude'

export function useAgents() {
  return useApi<Agent[]>('/api/agents')
}

// Without an ID this is the default agent, the one a new chat starts with.
export function useAgent(id?: string): Agent | undefined {
  return useAgents().data?.find((agent) => (id ? agent.id === id : agent.default))
}

// Until the list has loaded every control shows, so the usual ones don't pop in a moment late.
export function offers(agent: Agent | undefined, feature: keyof Agent['features']): boolean {
  return agent === undefined || Boolean(agent.features[feature])
}

// What messages on screen call the agent.
export function agentName(agent: Agent | undefined): string {
  return !agent || agent.protocol === 'claude' ? 'Claude' : agent.name
}
