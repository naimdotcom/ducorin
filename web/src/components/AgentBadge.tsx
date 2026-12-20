import { useAgentName, useAgents } from '../chat/useAgent'
import type { Agent } from '../types'
import './agentBadge.css'

export type AgentTileSize = 20 | 30 | 44

const customHueCount = 8

function hashString(value: string): number {
  let hash = 0
  for (let i = 0; i < value.length; i += 1) {
    hash = (hash * 31 + value.charCodeAt(i)) | 0
  }
  return Math.abs(hash)
}

function firstTileLetter(label: string): string {
  const trimmed = label.trim()
  const match = /[A-Za-z0-9]/.exec(trimmed)
  return (match ? match[0] : trimmed[0] ?? '?').toUpperCase()
}

function resolveTile(id: string, agent: Agent | undefined, fallbackName: string): { letter: string; toneClass: string } {
  const key = id.toLowerCase()
  const lowerName = (agent?.name ?? fallbackName).toLowerCase()
  if (agent?.protocol === 'claude' || key === 'claude' || lowerName.includes('claude')) {
    return { letter: 'C', toneClass: 'agent-tile-claude' }
  }
  if (key.includes('codex') || lowerName.includes('codex')) {
    return { letter: 'X', toneClass: 'agent-tile-codex' }
  }
  if (key.includes('antigravity') || key === 'agy' || lowerName.includes('antigravity')) {
    return { letter: 'A', toneClass: 'agent-tile-antigravity' }
  }
  const hue = hashString(id) % customHueCount
  return { letter: firstTileLetter(agent?.name || fallbackName), toneClass: `agent-tile-hue-${hue}` }
}

type AgentBadgeProps = {
  agent: string
  size?: AgentTileSize
  className?: string
}

export default function AgentBadge({ agent, size = 20, className }: AgentBadgeProps) {
  const agents = useAgents().data
  const nameOf = useAgentName()
  const record = agents?.find((each) => each.id === agent)
  const label = nameOf(agent)
  const { letter, toneClass } = resolveTile(agent, record, label)
  const classes = ['agent-tile', `agent-tile-${size}`, toneClass, className].filter(Boolean).join(' ')

  return (
    <span className={classes} title={label} aria-label={label}>
      {letter}
    </span>
  )
}

export function AgentTileStack({ agents, size = 20 }: { agents: string[]; size?: AgentTileSize }) {
  if (agents.length === 0) return null
  return (
    <span className="agent-tile-stack">
      {agents.map((id) => (
        <AgentBadge key={id} agent={id} size={size} />
      ))}
    </span>
  )
}
