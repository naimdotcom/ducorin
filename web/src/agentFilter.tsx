import { useCallback, useMemo, useState, type ReactNode } from 'react'
import { AgentFilterContext } from './agentFilterContext'

const storageKey = 'ducorin.agentFilter'

function readStoredFilter(): string | undefined {
  const value = localStorage.getItem(storageKey)
  return value ? value : undefined
}

export function AgentFilterProvider({ children }: { children: ReactNode }) {
  const [agentFilter, setAgentFilterState] = useState<string | undefined>(readStoredFilter)

  const setAgentFilter = useCallback((agentId: string | undefined) => {
    if (agentId) localStorage.setItem(storageKey, agentId)
    else localStorage.removeItem(storageKey)
    setAgentFilterState(agentId)
  }, [])

  const value = useMemo(() => ({ agentFilter, setAgentFilter }), [agentFilter, setAgentFilter])
  return <AgentFilterContext.Provider value={value}>{children}</AgentFilterContext.Provider>
}
