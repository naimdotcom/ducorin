import { Puzzle } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'wouter'
import { useAgents } from '../chat/useAgent'
import SetupChecklist from './SetupChecklist'
import './noAgent.css'

// Shown once the list has loaded and nothing in it can take a message.
export default function NoAgent({ local = true }: { local?: boolean }) {
  const agents = useAgents().data
  const [showChecklist, setShowChecklist] = useState(false)

  if (!agents || agents.some((agent) => agent.state === 'ready')) return null

  const listed = agents.filter((agent) => agent.state !== 'removed')
  const offOnly = listed.length > 0 && listed.every((agent) => agent.state === 'off')
  const description = offOnly
    ? `${listed.map((agent) => agent.name).join(', ')} ${listed.length === 1 ? 'is' : 'are'} turned off. Turn one on to start chatting.`
    : 'Install Claude Code, Codex or Antigravity on your computer, or add your own.'

  return (
    <section className="no-agent" aria-label="No agent ready">
      <div className="no-agent-icon" aria-hidden="true">
        <Puzzle size={28} strokeWidth={1.7} />
      </div>
      <h2 className="no-agent-title">{offOnly ? 'No agent turned on' : 'No agent installed'}</h2>
      <p className="no-agent-text">{description}</p>
      <div className="no-agent-actions">
        <Link className="btn btn-primary" href="/settings/agents">
          Set up an agent
        </Link>
        <button
          type="button"
          className="btn btn-ghost"
          onClick={() => setShowChecklist((open) => !open)}
        >
          {showChecklist ? 'Hide setup checklist' : 'Show setup checklist'}
        </button>
      </div>
      {listed.some((agent) => agent.state === 'notInstalled' && agent.installHelp) && (
        <div className="no-agent-links">
          {listed.map(
            (agent) =>
              agent.state === 'notInstalled' &&
              agent.installHelp && (
                <a
                  key={agent.id}
                  className="link-button"
                  href={agent.installHelp}
                  target="_blank"
                  rel="noreferrer"
                >
                  How to install {agent.name}
                </a>
              ),
          )}
        </div>
      )}
      {showChecklist && (
        <div className="no-agent-checklist">
          <SetupChecklist local={local} alwaysShow />
        </div>
      )}
    </section>
  )
}
