import { useEffect, useState } from 'react'
import { errorMessage, useApi } from '../api'
import { currentSubscription, pushSupport, turnOnPush } from '../push'

type NotificationStatus = {
  publicKey: string
  tailscaleHttps: boolean
}

type PromptState = 'checking' | 'ready' | 'subscribed' | 'blocked' | 'insecure' | 'unsupported'

function initialPromptState(): PromptState {
  const support = pushSupport()
  if (support !== 'ready') return support
  return Notification.permission === 'denied' ? 'blocked' : 'checking'
}

export default function PushPrompt({ local }: { local: boolean }) {
  const status = useApi<NotificationStatus>(local ? null : '/api/notifications')
  const [state, setState] = useState<PromptState>(initialPromptState)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()

  useEffect(() => {
    if (local || state !== 'checking') return
    currentSubscription().then(
      (subscription) => setState(subscription && Notification.permission === 'granted' ? 'subscribed' : 'ready'),
      () => setState('ready'),
    )
  }, [local, state])

  if (local || state === 'checking' || state === 'subscribed' || state === 'unsupported') return null

  if (state === 'insecure') {
    return (
      <section className="card push-prompt">
        <p className="hint">
          {status.data?.tailscaleHttps
            ? 'Open Tether over HTTPS (scan the QR code on your computer again) to turn on phone notifications.'
            : 'Phone notifications need HTTPS. Enable HTTPS Certificates in Tailscale DNS settings on your computer.'}
        </p>
      </section>
    )
  }

  if (state === 'blocked') {
    return (
      <section className="card push-prompt">
        <strong>Notifications are blocked</strong>
        <p className="hint">
          To get notified on Android: allow notifications in Chrome site settings (address bar icon → Permissions), allow
          them in Android Settings → Apps → Tether/Chrome → Notifications, and set Battery to Unrestricted.
        </p>
      </section>
    )
  }

  const enable = async () => {
    if (!status.data?.publicKey) return
    setBusy(true)
    setError(undefined)
    try {
      await turnOnPush(status.data.publicKey)
      setState('subscribed')
    } catch (caught) {
      setState(Notification.permission === 'denied' ? 'blocked' : 'ready')
      setError(errorMessage(caught))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="card push-prompt">
      <div className="push-prompt-row">
        <div className="push-prompt-text">
          <strong>Turn on notifications</strong>
          <span className="hint">Get alerted on this phone when Claude finishes or needs permission.</span>
        </div>
        <button type="button" className="primary-button" disabled={busy || !status.data} onClick={enable}>
          {busy ? 'Turning on…' : 'Turn on notifications'}
        </button>
      </div>
      {error && <p className="form-error">{error}</p>}
    </section>
  )
}
