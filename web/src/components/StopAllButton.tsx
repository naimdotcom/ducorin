import { Square } from 'lucide-react'
import { useState } from 'react'
import { apiPost, errorMessage } from '../api'
import '../chat/chat.css'
import Sheet from '../chat/Sheet'
import './StopAllButton.css'

type Props = {
  fullWidth?: boolean
  variant?: 'button' | 'row'
  onStopped?: () => void
}

export default function StopAllButton({ fullWidth, variant = 'button', onStopped }: Props) {
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [stopping, setStopping] = useState(false)
  const [error, setError] = useState<string>()

  const openConfirm = () => {
    setError(undefined)
    setConfirmOpen(true)
  }

  const stopAll = async () => {
    setStopping(true)
    setError(undefined)
    try {
      await apiPost('/api/stop-all', {})
      setConfirmOpen(false)
      onStopped?.()
    } catch (caught) {
      setError(errorMessage(caught))
    } finally {
      setStopping(false)
    }
  }

  return (
    <>
      {variant === 'row' ? (
        <button type="button" className="ui-row stop-all-row" onClick={openConfirm}>
          <span className="ui-row-icon" aria-hidden="true">
            <Square size={18} strokeWidth={1.9} />
          </span>
          <span className="ui-row-main">
            <span className="ui-row-title stop-all-row-title">Stop everything</span>
          </span>
        </button>
      ) : (
        <button
          type="button"
          className={`btn btn-danger stop-all-button${fullWidth ? ' btn-block' : ''}`}
          onClick={openConfirm}
        >
          Stop everything
        </button>
      )}

      {confirmOpen && (
        <Sheet title="Stop everything?" onClose={() => !stopping && setConfirmOpen(false)}>
          <div className="stop-all-dialog">
            <p className="stop-all-text">
              This interrupts and ends every agent process Ducorin runs, and denies every pending permission request.
            </p>
            <p className="hint">It cannot stop agents running in VS Code or a terminal.</p>
            {error && <p className="form-error">{error}</p>}
            <div className="stop-all-actions">
              <button
                type="button"
                className="btn btn-secondary"
                disabled={stopping}
                onClick={() => setConfirmOpen(false)}
              >
                Cancel
              </button>
              <button type="button" className="btn btn-danger" disabled={stopping} onClick={stopAll}>
                {stopping ? 'Stopping…' : 'Stop everything'}
              </button>
            </div>
          </div>
        </Sheet>
      )}
    </>
  )
}
