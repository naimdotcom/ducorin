import { ChevronLeft } from 'lucide-react'
import { useEffect, useState } from 'react'
import { apiPost, apiPut, errorMessage, useApi } from '../api'
import IconLink from '../components/IconLink'
import { currentSubscription, pruneExpiredSubscription, pushSupport, turnOffPush, turnOnPush } from '../push'
import type { Project } from '../types'
import '../pages/settings.css'
import { SwitchRow } from './Switch'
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
  const projects = useApi<Project[]>('/api/projects')
  const [device, setDevice] = useState<DeviceState>(initialDeviceState)
  const [message, setMessage] = useState<{ text: string; ok: boolean }>()
  const [testing, setTesting] = useState(false)
  const [mutingProject, setMutingProject] = useState<string>()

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
    setMessage(undefined)
    try {
      await apiPut('/api/notifications', { ...status.data.preferences, ...change })
      status.reload()
    } catch (caught) {
      setMessage({ text: errorMessage(caught), ok: false })
    }
  }

  const setProjectAlerts = async (project: Project, enabled: boolean) => {
    setMutingProject(project.id)
    setMessage(undefined)
    try {
      await apiPut(`/api/projects/${encodeURIComponent(project.id)}/mute`, { muted: !enabled })
      projects.reload()
    } catch (caught) {
      setMessage({ text: errorMessage(caught), ok: false })
    } finally {
      setMutingProject(undefined)
    }
  }

  const sendTest = async () => {
    setTesting(true)
    setMessage(undefined)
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
        .map((result) =>
          `${result.host || 'push service'}: ${result.status ? `status ${result.status}` : ''}${result.error ? ` ${result.error}` : ''}`.trim(),
        )
      setMessage({
        text: `Delivered to ${report.delivered} of ${report.total} devices (${failures.join('; ')}).`,
        ok: false,
      })
    } catch (caught) {
      setMessage({ text: errorMessage(caught), ok: false })
    } finally {
      setTesting(false)
    }
  }

  const data = status.data
  const preferences = data?.preferences
  const projectList = projects.data ?? []

  return (
    <main className="page settings-page">
      <header className="page-header">
        <IconLink href="/settings" label="Settings">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Notifications</h1>
      </header>

      {status.error && <p className="form-error">{status.error.message}</p>}
      {!data && !status.error && <p className="hint">Loading notification settings…</p>}

      {data && preferences && (
        <>
          <div className="settings-section-label">Alerts</div>
          <section className="ui-group" aria-label="Alerts">
            {!local && <DevicePushRow device={device} status={data} onSwitch={switchDevice} />}

            {local && !data.tailscaleHttps && (
              <div className="ui-row ui-row-flush">
                <div className="ui-row-main">
                  <div className="ui-row-title">HTTPS required for phone push</div>
                  <div className="ui-row-sub settings-wrap-sub">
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
                onChange={(checked) => void setPreference({ mac: checked })}
              />
            )}

            <SwitchRow
              title="Push when an agent finishes"
              subtitle="Not only when it needs you"
              checked={preferences.finished}
              onChange={(checked) => void setPreference({ finished: checked })}
            />

            <SwitchRow
              title="Answer from phone"
              subtitle="Allow or deny remotely"
              checked={preferences.answerFromPhone}
              onChange={(checked) => void setPreference({ answerFromPhone: checked })}
            />
          </section>

          <div className="settings-section-label">Quiet hours</div>
          <section className="ui-group" aria-label="Quiet hours">
            <SwitchRow
              title="Quiet hours"
              subtitle={
                preferences.quietHoursEnabled
                  ? `${preferences.quietHoursStart}–${preferences.quietHoursEnd}${
                      preferences.quietHoursAllowNeedsYou ? ' · needs-you breaks through' : ''
                    }`
                  : 'Needs-you still breaks through'
              }
              checked={preferences.quietHoursEnabled}
              onChange={(checked) => void setPreference({ quietHoursEnabled: checked })}
            />

            {preferences.quietHoursEnabled && (
              <div className="quiet-hours-panel">
                <div className="quiet-hours-times">
                  <label className="quiet-hours-field">
                    <span>From</span>
                    <input
                      type="time"
                      className="settings-input quiet-hours-input"
                      value={preferences.quietHoursStart}
                      onChange={(event) => {
                        if (event.target.value) void setPreference({ quietHoursStart: event.target.value })
                      }}
                    />
                  </label>
                  <label className="quiet-hours-field">
                    <span>To</span>
                    <input
                      type="time"
                      className="settings-input quiet-hours-input"
                      value={preferences.quietHoursEnd}
                      onChange={(event) => {
                        if (event.target.value) void setPreference({ quietHoursEnd: event.target.value })
                      }}
                    />
                  </label>
                </div>
                <label className="quiet-hours-allow">
                  <input
                    type="checkbox"
                    checked={preferences.quietHoursAllowNeedsYou}
                    onChange={(event) => void setPreference({ quietHoursAllowNeedsYou: event.target.checked })}
                  />
                  <span>Still notify when an agent needs you</span>
                </label>
              </div>
            )}
          </section>

          {projectList.length > 0 && (
            <>
              <div className="settings-section-label">Per project</div>
              <section className="ui-group" aria-label="Per-project notifications">
                {projectList.map((project) => (
                  <SwitchRow
                    key={project.id}
                    title={project.name}
                    checked={!project.muted}
                    disabled={mutingProject === project.id}
                    onChange={(enabled) => void setProjectAlerts(project, enabled)}
                  />
                ))}
              </section>
            </>
          )}

          <div className="notifications-test-wrap">
            <button
              type="button"
              className="btn btn-secondary btn-block notifications-test-btn"
              disabled={testing}
              onClick={() => void sendTest()}
            >
              {testing ? 'Sending test…' : 'Send test notification'}
            </button>
          </div>

          {message && (
            <p className={`${message.ok ? 'form-success' : 'form-error'} notifications-feedback`}>
              {message.text}
            </p>
          )}
        </>
      )}
    </main>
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
      <div className="ui-row ui-row-flush">
        <div className="ui-row-main">
          <div className="ui-row-title">Push on this phone</div>
          <div className="ui-row-sub settings-wrap-sub">
            {status.tailscaleHttps
              ? 'Open Ducorin over HTTPS to enable push'
              : 'Enable HTTPS Certificates in Tailscale DNS'}
          </div>
        </div>
      </div>
    )
  }
  if (device === 'unsupported') {
    return (
      <div className="ui-row ui-row-flush">
        <div className="ui-row-main">
          <div className="ui-row-title">Push on this phone</div>
          <div className="ui-row-sub">Not supported in this browser</div>
        </div>
      </div>
    )
  }
  if (device === 'blocked') {
    return (
      <div className="ui-row ui-row-flush">
        <div className="ui-row-main">
          <div className="ui-row-title">Push on this phone</div>
          <div className="ui-row-sub settings-wrap-sub">Blocked in browser notification settings</div>
        </div>
      </div>
    )
  }
  return (
    <SwitchRow
      title="Push on this phone"
      subtitle="Alerts for this device"
      checked={device === 'on'}
      disabled={device === 'switching'}
      onChange={(on) => onSwitch(on)}
    />
  )
}
