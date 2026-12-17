import { RotateCw } from 'lucide-react'

export default function ReloadButton() {
  return (
    <button
      type="button"
      className="icon-button"
      onClick={() => window.location.reload()}
      aria-label="Reload page"
      title="Reload page"
    >
      <RotateCw size={18} strokeWidth={1.75} aria-hidden="true" />
    </button>
  )
}
