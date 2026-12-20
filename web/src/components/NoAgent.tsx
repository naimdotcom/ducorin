import { Bot } from 'lucide-react'
import { Link } from 'wouter'
import { useAgents } from '../chat/useAgent'
import EmptyState from './EmptyState'

// Shown once the list has loaded and nothing in it can take a message.
export default function NoAgent() {
  const agents = useAgents().data
  if (!agents || agents.some((agent) => agent.state === 'ready')) return null
  const listed = agents.filter((agent) => agent.state !== 'removed')
  const why = listed.map((agent) => `${agent.name}: ${agent.state === 'off' ? 'turned off' : 'not installed'}`)
  return (
    <>
      <EmptyState
        icon={<Bot size={22} strokeWidth={1.75} />}
        description={`No coding agent is ready.${why.length > 0 ? ` ${why.join(' · ')}.` : ''}`}
        action={
          <Link className="secondary-button" href="/settings">
            Open Add-ons settings
          </Link>
        }
      />
      {listed.map(
        (agent) =>
          agent.state === 'notInstalled' &&
          agent.installHelp && (
            <a key={agent.id} className="link-button" href={agent.installHelp} target="_blank" rel="noreferrer">
              How to install {agent.name}
            </a>
          ),
      )}
    </>
  )
}
