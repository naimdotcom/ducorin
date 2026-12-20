import type { SessionStatus } from '../types'
import './statusDot.css'

const labels: Record<SessionStatus, string> = {
  working: 'Working',
  needs_you: 'Needs you',
  idle: 'Idle',
}

type StatusDotProps = {
  status: SessionStatus | undefined
  showIdle?: boolean
  size?: 'sm' | 'md'
  className?: string
  decorative?: boolean
}

export default function StatusDot({
  status,
  showIdle = false,
  size = 'md',
  className,
  decorative = false,
}: StatusDotProps) {
  const effective = status ?? (showIdle ? 'idle' : undefined)
  if (!effective || (effective === 'idle' && !showIdle)) return null
  const classes = ['status-dot', size === 'sm' ? 'status-dot-sm' : '', `status-${effective}`, className]
    .filter(Boolean)
    .join(' ')

  if (decorative) {
    return <span className={classes} aria-hidden="true" />
  }
  return <span className={classes} title={labels[effective]} aria-label={labels[effective]} />
}
