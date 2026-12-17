import type { ReactNode } from 'react'
import './emptyState.css'

type EmptyStateProps = {
  icon: ReactNode
  description: string
  action?: ReactNode
  compact?: boolean
}

export default function EmptyState({ icon, description, action, compact }: EmptyStateProps) {
  return (
    <div className={`empty-state${compact ? ' empty-state-compact' : ''}`}>
      <div className="empty-state-icon" aria-hidden="true">
        {icon}
      </div>
      <p className="empty-state-text">{description}</p>
      {action && <div className="empty-state-action">{action}</div>}
    </div>
  )
}
