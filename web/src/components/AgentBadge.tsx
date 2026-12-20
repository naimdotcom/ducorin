import { useAgentName } from '../chat/useAgent'
import './agentBadge.css'

export default function AgentBadge({ agent }: { agent: string }) {
  const name = useAgentName()
  return <span className="agent-badge">{name(agent)}</span>
}
