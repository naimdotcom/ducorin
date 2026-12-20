import { WifiOff } from 'lucide-react'

export default function OfflineBanner({
  message = "Can't reach your computer · retrying…",
}: {
  message?: string
}) {
  return (
    <div className="ui-banner ui-banner-accent offline-banner" role="status">
      <WifiOff size={18} strokeWidth={1.9} aria-hidden="true" />
      <span>{message}</span>
    </div>
  )
}
