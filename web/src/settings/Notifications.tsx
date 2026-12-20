import { useEffect, useState } from 'react'
import { apiPost, apiPut, errorMessage, useApi } from '../api'
import { currentSubscription, pruneExpiredSubscription, pushSupport, turnOffPush, turnOnPush } from '../push'
import './notifications.css'

type Preferences = {
  mac: boolean
  finished: boolean
  answerFromPhone: boolean
  quietHoursEnabled: boolean
  quietHoursStart: string
  quietHoursEnd: string
  quietHoursAllowNeedsYou: boolean
}

type PushResult = { host: string; status?: number; ok: boolean; error?: string }
type SendReport = { total: number; delivered: number; results: PushResult[] }

type NotificationStatus = {
  preferences: Preferences
  publicKey: string
  macSupported: boolean
  tailscaleHttps: boolean
  problem?: string
}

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
    <section className="settings-card">
      {!local && <DevicePushRow device={device} status={data} onSwitch={switchDevice} />}

      {local && !data.tailscaleHttps && (
        <div className="settings-row">
          <div className="settings-row-main">
            <div className="settings-row-title">HTTPS required for phone push</div>
            <div className="settings-row-sub">
              Turn on HTTPS Certificates in Tailscale DNS settings.
              {data.problem ? ` (${data.problem})` : ''}
            </div>
          </div>
        </div>
      )}

      {data.macSupported && (
        <SwitchRow
          title="Show on this computer"
          subtitle="Desktop notifications on macOS"
          checked={preferences.mac}
          onChange={(checked) => setPreference({ mac: checked })}
        />
      )}

      <SwitchRow
        title="Push on finish"
        subtitle="Notify when an agent finishes, not only when it needs you"
        checked={preferences.finished}
        onChange={(checked) => setPreference({ finished: checked })}
      />

      <SwitchRow
        title="Answer from phone"
        subtitle="Allow or deny permission requests remotely"
        checked={preferences.answerFromPhone}
        onChange={(checked) => setPreference({ answerFromPhone: checked })}
      />

      <SwitchRow
        title="Quiet hours"
        subtitle={
          preferences.quietHoursEnabled
            ? `${preferences.quietHoursStart} to ${preferences.quietHoursEnd}`
            : 'Off'
        }
        checked={preferences.quietHoursEnabled}
        onChange={(checked) => setPreference({ quietHoursEnabled: checked })}
      />

      {preferences.quietHoursEnabled && (
        <div className="quiet-hours-panel">
          <div className="quiet-hours-times">
            <label className="quiet-hours-field">
              From
              <input
                type="time"
                value={preferences.quietHoursStart}
                onChange={(event) => {
                  if (event.target.value) void setPreference({ quietHoursStart: event.target.value })
                }}
              />
            </label>
            <label className="quiet-hours-field">
              To
              <input
                type="time"
                value={preferences.quietHoursEnd}
                onChange={(event) => {
                  if (event.target.value) void setPreference({ quietHoursEnd: event.target.value })
                }}
              />
            </label>
          </div>
          <label className="choice">
            <input
              type="checkbox"
              checked={preferences.quietHoursAllowNeedsYou}
              onChange={(event) => setPreference({ quietHoursAllowNeedsYou: event.target.checked })}
            />
            Still notify when an agent needs you
          </label>
        </div>
      )}

      <div className="settings-row">
        <div className="settings-row-main">
          <div className="settings-row-title">Test notification</div>
          <div className="settings-row-sub">Send a push to all subscribed devices</div>
        </div>
        <button type="button" className="settings-pill settings-pill-action" onClick={sendTest}>
          Send test
        </button>
      </div>

      {message && (
        <p className={`${message.ok ? 'form-success' : 'form-error'} settings-row-message`}>
          {message.text}
        </p>
      )}
    </section>
  )
}

function SwitchRow({
  title,
  subtitle,
  checked,
  disabled,
  onChange,
}: {
  title: string
  subtitle?: string
  checked: boolean
  disabled?: boolean
  onChange: (checked: boolean) => void
}) {
  return (
    <div className="settings-row">
      <div className="settings-row-main">
        <div className="settings-row-title">{title}</div>
        {subtitle && <div className="settings-row-sub">{subtitle}</div>}
      </div>
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        aria-label={title}
        className={`settings-switch${checked ? ' is-on' : ''}`}
        disabled={disabled}
        onClick={() => onChange(!checked)}
      >
        <span className="settings-switch-thumb" />
      </button>
    </div>
  )
}

function DevicePushRow({
  device,
  status,
  onSwitch,
}: {
  device: DeviceState
  status: NotificationStatus
  onSwitch: (on: boolean) => void
}) {
  if (device === 'checking') return null
  if (device === 'insecure') {
    return (
      <div className="settings-row">
        <div className="settings-row-main">
          <div className="settings-row-title">Push on this phone</div>
          <div className="settings-row-sub">
            {status.tailscaleHttps
              ? 'Open Tether over HTTPS to enable push'
              : 'Enable HTTPS Certificates in Tailscale DNS'}
          </div>
        </div>
      </div>
    )
  }
  if (device === 'unsupported') {
    return (
      <div className="settings-row">
        <div className="settings-row-main">
          <div className="settings-row-title">Push on this phone</div>
          <div className="settings-row-sub">Not supported in this browser</div>
        </div>
      </div>
    )
  }
  if (device === 'blocked') {
    return (
      <div className="settings-row">
        <div className="settings-row-main">
          <div className="settings-row-title">Push on this phone</div>
          <div className="settings-row-sub">Blocked in browser notification settings</div>
        </div>
      </div>
    )
  }
  return (
    <SwitchRow
      title="Push on this phone"
      subtitle="Allow and Needs you"
      checked={device === 'on'}
      disabled={device === 'switching'}
      onChange={(on) => onSwitch(on)}
    />
  )
}
