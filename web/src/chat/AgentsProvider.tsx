import { useEffect, type ReactNode } from 'react'
import { useApi } from '../api'
import type { Agent } from '../types'
import { AgentsContext } from './useAgent'

export default function AgentsProvider({ children }: { children: ReactNode }) {
  const agents = useApi<Agent[]>('/api/agents')
  const { reload } = agents

  // Add-ons change on the computer, so the phone asks again when it comes back to the screen.
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === 'visible') reload()
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => document.removeEventListener('visibilitychange', onVisible)
  }, [reload])

  return <AgentsContext.Provider value={agents}>{children}</AgentsContext.Provider>
}
