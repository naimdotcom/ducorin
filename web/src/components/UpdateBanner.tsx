import { RefreshCw } from 'lucide-react'

export default function UpdateBanner() {
  return (
    <div className="ui-banner ui-banner-accent update-banner" role="status">
      <RefreshCw size={18} strokeWidth={1.9} aria-hidden="true" />
      <span>Update ready · Ducorin restarts when your chats finish</span>
    </div>
  )
}
