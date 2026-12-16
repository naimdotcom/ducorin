import type { SessionStatus } from '../types'

const labels: Record<SessionStatus, string> = {
  working: 'Claude is working',
  needs_you: 'Waiting for you',
  idle: 'Finished',
}

export default function StatusDot({ status }: { status: SessionStatus | undefined }) {
  if (!status || status === 'idle') return null
  return <span className={`status-dot status-${status}`} title={labels[status]} aria-label={labels[status]} />
}
