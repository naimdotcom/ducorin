import { useApi } from '../api'
import type { Agent } from '../types'

export function useDefaultAgent(): Agent | undefined {
  return useApi<Agent[]>('/api/agents').data?.find((agent) => agent.default)
}

// Until the list has loaded every control shows, so the usual ones don't pop in a moment late.
export function offers(agent: Agent | undefined, feature: keyof Agent['features']): boolean {
  return agent === undefined || Boolean(agent.features[feature])
}
