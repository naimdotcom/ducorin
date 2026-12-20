import { createContext, useContext } from 'react'

export type AgentFilterValue = {
  agentFilter: string | undefined
  setAgentFilter: (agentId: string | undefined) => void
}

export const AgentFilterContext = createContext<AgentFilterValue | null>(null)

export function useAgentFilter(): [string | undefined, (agentId: string | undefined) => void] {
  const context = useContext(AgentFilterContext)
  if (!context) throw new Error('useAgentFilter needs an AgentFilterProvider')
  return [context.agentFilter, context.setAgentFilter]
}
