import { createContext, useContext } from 'react'
import type { ApiState } from '../api'
import type { Agent } from '../types'

export const claudeAgentId = 'claude'

// Every page shows agent names, so the list is fetched once, by AgentsProvider.
export const AgentsContext = createContext<ApiState<Agent[]> | null>(null)

export function useAgents(): ApiState<Agent[]> {
  const agents = useContext(AgentsContext)
  if (!agents) throw new Error('useAgents needs an AgentsProvider')
  return agents
}

// Who owns a chat, and whether it can be talked to.
export type ChatAgent =
  | { kind: 'loading' }
  | { kind: 'ready'; agent: Agent }
  | { kind: 'unavailable'; agent: Agent }
  | { kind: 'missing' }

export function useAgent(id: string | undefined): ChatAgent {
  const { data } = useAgents()
  if (!data || id === undefined) return { kind: 'loading' }
  const agent = data.find((each) => each.id === id)
  if (!agent) return { kind: 'missing' }
  return { kind: agent.state === 'ready' ? 'ready' : 'unavailable', agent }
}

// What messages on screen call an agent.
export function agentName(agent: Agent | undefined): string {
  if (!agent) return 'The agent'
  return agent.protocol === 'claude' ? 'Claude' : agent.name
}

export function useAgentName(): (id: string) => string {
  const { data } = useAgents()
  return (id) => {
    const agent = data?.find((each) => each.id === id)
    return agent ? agentName(agent) : id === claudeAgentId ? 'Claude' : id
  }
}

export function unavailableReason(agent: Agent): string {
  if (agent.state === 'notInstalled') return `${agentName(agent)} is not installed on your computer.`
  const change = agent.state === 'removed' ? 'was removed. Restore it' : 'is turned off. Turn it on'
  return `${agentName(agent)} ${change} in Settings > Add-ons on your computer.`
}

export function offers(agent: Agent, feature: keyof Agent['features']): boolean {
  return Boolean(agent.features[feature])
}
