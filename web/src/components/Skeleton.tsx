import './skeleton.css'

export function HomeSkeleton({ count = 5 }: { count?: number }) {
  return (
    <div className="skeleton-home" aria-busy="true" aria-label="Loading">
      <div className="skeleton skeleton-chip-bar" />
      <div className="skeleton skeleton-banner" />
      {Array.from({ length: count }, (_, index) => (
        <div key={index} className="skeleton-item-row">
          <div className="skeleton skeleton-tile" />
          <div className="skeleton-row-main">
            <div className="skeleton skeleton-title-sm" />
            <div className="skeleton skeleton-subtitle-lg" />
          </div>
        </div>
      ))}
    </div>
  )
}

export function ListSkeleton({ count = 5 }: { count?: number }) {
  return (
    <div className="skeleton-list" aria-busy="true" aria-label="Loading">
      {Array.from({ length: count }, (_, index) => (
        <div key={index} className="skeleton-item-row">
          <div className="skeleton skeleton-tile" />
          <div className="skeleton-row-main">
            <div className="skeleton skeleton-title-sm" />
            <div className="skeleton skeleton-subtitle-lg" />
          </div>
        </div>
      ))}
    </div>
  )
}

export function ChatSkeleton() {
  return (
    <div className="skeleton-chat" aria-busy="true" aria-label="Loading chat">
      <div className="skeleton-bubble">
        <div className="skeleton skeleton-line skeleton-line-short" />
      </div>
      <div className="skeleton-reply">
        <div className="skeleton skeleton-line" />
        <div className="skeleton skeleton-line" />
        <div className="skeleton skeleton-line skeleton-line-medium" />
      </div>
      <div className="skeleton-tool">
        <div className="skeleton skeleton-line skeleton-line-short" />
      </div>
      <div className="skeleton-reply">
        <div className="skeleton skeleton-line" />
        <div className="skeleton skeleton-line skeleton-line-short" />
      </div>
    </div>
  )
}

export function UsageSkeleton() {
  return (
    <div className="skeleton-usage" aria-busy="true" aria-label="Loading usage">
      <div className="card skeleton-card">
        <div className="skeleton skeleton-title" />
        <div className="skeleton skeleton-bar" />
        <div className="skeleton skeleton-bar" />
      </div>
      <div className="usage-cost-grid">
        {Array.from({ length: 3 }, (_, index) => (
          <div key={index} className="card skeleton-cost-card">
            <div className="skeleton skeleton-meta" />
            <div className="skeleton skeleton-value" />
            <div className="skeleton skeleton-meta" />
          </div>
        ))}
      </div>
      <div className="card skeleton-card">
        <div className="skeleton skeleton-title" />
        <div className="skeleton skeleton-chart" />
      </div>
    </div>
  )
}

export function ChangesSkeleton() {
  return (
    <div className="skeleton-changes" aria-busy="true" aria-label="Loading git status">
      <div className="skeleton-branch-bar">
        <div className="skeleton skeleton-meta" />
      </div>
      <ListSkeleton count={4} />
    </div>
  )
}

export function HistorySkeleton() {
  return (
    <div className="skeleton-history" aria-busy="true" aria-label="Loading history">
      {Array.from({ length: 4 }, (_, index) => (
        <div key={index} className="card skeleton-card">
          <div className="skeleton-history-top">
            <div className="skeleton skeleton-meta" />
            <div className="skeleton skeleton-pill" />
          </div>
          <div className="skeleton skeleton-line" />
          <div className="skeleton skeleton-subtitle" />
        </div>
      ))}
    </div>
  )
}
