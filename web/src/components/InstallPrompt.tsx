import { Download, Share } from 'lucide-react'
import { useState } from 'react'
import { installApp, useInstallState } from '../installApp'

// Kept for this tab only, so the card comes back each time the app or browser is opened again.
const hiddenKey = 'ducorin.installPromptHidden'

function IosSteps() {
  return (
    <>
      Tap <Share size={13} strokeWidth={2} aria-label="Share" className="install-prompt-icon" /> in Safari, then “Add to
      Home Screen”.
    </>
  )
}

// A card on Home that returns at every start until the app is installed.
export function InstallPopup() {
  const state = useInstallState()
  const [hidden, setHidden] = useState(() => sessionStorage.getItem(hiddenKey) === '1')

  if (hidden || state === 'unavailable' || state === 'installed') return null

  const hide = () => {
    sessionStorage.setItem(hiddenKey, '1')
    setHidden(true)
  }

  return (
    <section className="card install-prompt">
      <div className="install-prompt-row">
        <div className="install-prompt-text">
          <strong>Install Ducorin as an app</strong>
          <span className="hint">
            {state === 'ios' ? <IosSteps /> : 'Open it from your home screen or dock, full screen, without the browser bar.'}
          </span>
        </div>
        {state === 'ready' && (
          <button type="button" className="btn btn-primary btn-sm" onClick={() => void installApp()}>
            <Download size={15} strokeWidth={2} aria-hidden="true" />
            <span>Install</span>
          </button>
        )}
      </div>
      <button type="button" className="btn btn-ghost btn-sm install-prompt-hide" onClick={hide}>
        Not now
      </button>
    </section>
  )
}

// A row in Settings that stays until the app is installed.
export function InstallRow() {
  const state = useInstallState()

  if (state === 'unavailable' || state === 'installed') return null

  const content = (
    <>
      <span className="ui-row-icon" aria-hidden="true">
        <Download size={20} strokeWidth={1.8} />
      </span>
      <div className="ui-row-main">
        <div className="ui-row-title">Install app</div>
        <div className="ui-row-sub">{state === 'ios' ? <IosSteps /> : 'Add Ducorin to your home screen or dock'}</div>
      </div>
    </>
  )

  return (
    <>
      <div className="settings-section-label">App</div>
      <section className="ui-group" aria-label="App">
        {state === 'ready' ? (
          <button type="button" className="ui-row" onClick={() => void installApp()}>
            {content}
            <span className="btn btn-primary btn-sm">Install</span>
          </button>
        ) : (
          <div className="ui-row">{content}</div>
        )}
      </section>
    </>
  )
}
