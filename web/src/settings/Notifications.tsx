import { useEffect, useState } from 'react'
import { apiPost, apiPut, errorMessage, useApi } from '../api'
import { currentSubscription, pruneExpiredSubscription, pushSupport, turnOffPush, turnOnPush } from '../push'

type Preferences = { mac: boolean; finished: boolean; answerFromPhone: boolean }

type PushResult = { host: string; status?: number; ok: boolean; error?: string }
type SendReport = { total: number; delivered: number; results: PushResult[] }

type NotificationStatus = {
  preferences: Preferences
  publicKey: string
  macSupported: boolean
  tailscaleHttps: boolean
  problem?: string
}

// What this browser can do about push, as one status so impossible combinations can't show.
type DeviceState = 'checking' | 'insecure' | 'unsupported' | 'blocked' | 'off' | 'on' | 'switching'

function initialDeviceState(): DeviceState {
  const support = pushSupport()
  if (support !== 'ready') return support
  return Notification.permission === 'denied' ? 'blocked' : 'checking'
}

export default function Notifications({ local }: { local: boolean }) {
  const status = useApi<NotificationStatus>('/api/notifications')
  const [device, setDevice] = useState<DeviceState>(initialDeviceState)
  const [message, setMessage] = useState<{ text: string; ok: boolean }>()

  useEffect(() => {
    if (device !== 'checking') return
    currentSubscription().then(
      (subscription) => setDevice(subscription && Notification.permission === 'granted' ? 'on' : 'off'),
      () => setDevice('off'),
    )
  }, [device])

  const switchDevice = async (on: boolean) => {
    if (!status.data) return
    setDevice('switching')
    setMessage(undefined)
    try {
      if (on) await turnOnPush(status.data.publicKey)
      else await turnOffPush()
      setDevice(on ? 'on' : 'off')
    } catch (caught) {
      setDevice(Notification.permission === 'denied' ? 'blocked' : 'off')
      setMessage({ text: errorMessage(caught), ok: false })
    }
  }

  const setPreference = async (change: Partial<Preferences>) => {
    if (!status.data) return
    try {
      await apiPut('/api/notifications', { ...status.data.preferences, ...change })
      status.reload()
    } catch (caught) {
      setMessage({ text: errorMessage(caught), ok: false })
    }
  }

  const sendTest = async () => {
    try {
      const report = await apiPost<SendReport>('/api/push/test', {})
      if (report.total === 0 || report.delivered < report.total) {
        const expired = await pruneExpiredSubscription().catch(() => false)
        if (expired || !(await currentSubscription().catch(() => null))) {
          setDevice('off')
        }
      }
      if (report.total === 0) {
        setMessage({ text: 'No subscribed devices found. Turn on notifications on your phone first.', ok: false })
        return
      }
      if (report.delivered === report.total) {
        setMessage({
          text: `Delivered to ${report.delivered} ${report.delivered === 1 ? 'device' : 'devices'}.`,
          ok: true,
        })
        return
      }
      const failures = report.results
        .filter((result) => !result.ok)
        .map((result) => `${result.host || 'push service'}: ${result.status ? `status ${result.status}` : ''}${result.error ? ` ${result.error}` : ''}`.trim())
      setMessage({
        text: `Delivered to ${report.delivered} of ${report.total} devices (${failures.join('; ')}).`,
        ok: false,
      })
    } catch (caught) {
      setMessage({ text: errorMessage(caught), ok: false })
    }
  }

  const data = status.data
  if (!data) return null
  const preferences = data.preferences
  return (
    <section className="card">
      <h2>Notifications</h2>

      {!local && <DevicePush device={device} status={data} onSwitch={switchDevice} />}
      {local && !data.tailscaleHttps && (
        <p className="hint">
          Phones need HTTPS for notifications. Turn on <strong>HTTPS Certificates</strong> in the Tailscale admin console
          (DNS page); Tether picks it up within a minute and the phone address switches to https.
          {data.problem && <span className="problem"> ({data.problem})</span>}
        </p>
      )}

      <div className="choice-list">
        {data.macSupported && (
          <label className="choice">
            <input type="checkbox" checked={preferences.mac} onChange={(event) => setPreference({ mac: event.target.checked })} />
            Show on the Mac with a sound
          </label>
        )}
        <label className="choice">
          <input type="checkbox" checked={preferences.finished} onChange={(event) => setPreference({ finished: event.target.checked })} />
          Also when Claude finishes (not only when it needs you)
        </label>
        <label className="choice">
          <input
            type="checkbox"
            checked={preferences.answerFromPhone}
            onChange={(event) => setPreference({ answerFromPhone: event.target.checked })}
          />
          Answer permission requests from the phone
        </label>
      </div>
      {preferences.answerFromPhone && (
        <p className="hint">Claude Code waits until you allow or deny, here or at the Mac.</p>
      )}
      {message && <p className={message.ok ? 'form-success' : 'form-error'}>{message.text}</p>}
      <button type="button" className="secondary-button" onClick={sendTest}>
        Send a test notification
      </button>
    </section>
  )
}

function DevicePush({ device, status, onSwitch }: { device: DeviceState; status: NotificationStatus; onSwitch: (on: boolean) => void }) {
  switch (device) {
    case 'insecure':
      return (
        <p className="hint">
          {status.tailscaleHttps
            ? 'Open Tether with its https address (scan the QR code on the Mac again) to turn on notifications.'
            : 'Notifications need HTTPS. On the Mac, turn on HTTPS Certificates in the Tailscale admin console (DNS page).'}
        </p>
      )
    case 'unsupported':
      return <p className="hint">This browser can't receive notifications. On Android, use Chrome.</p>
    case 'blocked':
      return (
        <p className="form-error">
          Notifications are blocked. In Android, allow them in Chrome site settings (tap the icon in the address bar) and
          in Android Settings → Apps → Tether/Chrome → Notifications, and set Battery to Unrestricted.
        </p>
      )
    case 'checking':
      return null
    default:
      return (
        <div className="device-push">
          <p className="hint">{device === 'on' ? 'This phone gets notifications.' : 'This phone gets no notifications yet.'}</p>
          <button
            type="button"
            className={device === 'on' ? 'secondary-button' : 'primary-button'}
            disabled={device === 'switching'}
            onClick={() => onSwitch(device !== 'on')}
          >
            {device === 'on' ? 'Turn off on this phone' : 'Turn on for this phone'}
          </button>
        </div>
      )
  }
}
