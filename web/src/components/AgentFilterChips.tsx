import { useAgentFilter } from '../agentFilterContext'
import { agentName, useAgents } from '../chat/useAgent'
import AgentBadge from './AgentBadge'
import StatusDot from './StatusDot'

type AgentFilterChipsProps = {
  allLabel?: string
  compact?: boolean
  workingIds?: Set<string>
  onlyIds?: string[]
  wrap?: boolean
}

export default function AgentFilterChips({
  allLabel = 'All',
  compact = false,
  workingIds,
  onlyIds,
  wrap = false,
}: AgentFilterChipsProps) {
  const { data: agents } = useAgents()
  const [selected, setSelected] = useAgentFilter()

  const enabledAgents = (agents ?? []).filter((agent) => agent.state === 'ready')
  const listed = onlyIds
    ? enabledAgents.filter((agent) => onlyIds.includes(agent.id))
    : enabledAgents

  const active = selected && listed.some((agent) => agent.id === selected) ? selected : undefined

  if (listed.length === 0) return null

  return (
    <div
      className={wrap ? 'chips-row chips-row-wrap' : 'chips-row'}
      role="group"
      aria-label="Filter by agent"
    >
      <button
        type="button"
        aria-pressed={active === undefined}
        className={`chip${compact ? ' chip-sm' : ''}${active === undefined ? ' is-active' : ''}`}
        onClick={() => setSelected(undefined)}
      >
        {allLabel}
      </button>
      {listed.map((agent) => {
        const isSelected = active === agent.id
        const isWorking = workingIds?.has(agent.id) ?? false
        return (
          <button
            key={agent.id}
            type="button"
            aria-pressed={isSelected}
            className={`chip${compact ? ' chip-sm' : ''}${isSelected ? ' is-active' : ''}`}
            onClick={() => setSelected(isSelected ? undefined : agent.id)}
          >
            <AgentBadge agent={agent.id} size={20} />
            <span>{agentName(agent)}</span>
            {isWorking && <StatusDot status="working" size="sm" decorative />}
          </button>
        )
      })}
    </div>
  )
}
