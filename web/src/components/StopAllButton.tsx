import { useState } from 'react'
import { apiPost, errorMessage } from '../api'
import '../chat/chat.css'
import Sheet from '../chat/Sheet'
import './StopAllButton.css'

type Props = {
  fullWidth?: boolean
  onStopped?: () => void
}

export default function StopAllButton({ fullWidth, onStopped }: Props) {
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [stopping, setStopping] = useState(false)
  const [error, setError] = useState<string>()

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
      <button
        type="button"
        className={`secondary-button danger stop-all-button${fullWidth ? ' stop-all-full' : ''}`}
        onClick={() => {
          setError(undefined)
          setConfirmOpen(true)
        }}
      >
        Stop everything
      </button>

      {confirmOpen && (
        <Sheet title="Stop everything?" onClose={() => !stopping && setConfirmOpen(false)}>
          <div className="stop-all-dialog">
            <p className="stop-all-text">
              This interrupts and ends every Claude process Tether runs, and denies every pending permission request.
            </p>
            <p className="hint">It cannot stop Claude running in VS Code or a terminal.</p>
            {error && <p className="form-error">{error}</p>}
            <div className="stop-all-actions">
              <button
                type="button"
                className="secondary-button"
                disabled={stopping}
                onClick={() => setConfirmOpen(false)}
              >
                Cancel
              </button>
              <button type="button" className="primary-button stop-all-confirm" disabled={stopping} onClick={stopAll}>
                {stopping ? 'Stopping…' : 'Stop everything'}
              </button>
            </div>
          </div>
        </Sheet>
      )}
    </>
  )
}
