import { useState, type FormEvent } from 'react'
import { apiDelete, apiPost, apiPut, errorMessage } from '../api'
import Sheet from '../chat/Sheet'
import { useAgents } from '../chat/useAgent'
import { useCapabilities } from '../live'
import { SwitchRow } from '../settings/Switch'
import type { Schedule, ScheduleInput } from '../types'
import {
  buildCronFromPreset,
  parseCronPreset,
  weekdayNames,
  type CronPreset,
  type CronPresetState,
} from './scheduleCron'

type FormStatus =
  | { kind: 'idle' }
  | { kind: 'saving' }
  | { kind: 'confirmDelete' }
  | { kind: 'deleting' }
  | { kind: 'error'; message: string }

type Props = {
  projectId: string
  schedule: Schedule | null
  initialConfirmDelete?: boolean
  onClose: () => void
  onSaved: () => void
}

const defaultCron = '0 8 * * *'

export default function ScheduleForm({
  projectId,
  schedule,
  initialConfirmDelete = false,
  onClose,
  onSaved,
}: Props) {
  const isEdit = schedule !== null
  const [name, setName] = useState(schedule?.name ?? '')
  const [description, setDescription] = useState(schedule?.description ?? '')
  const [prompt, setPrompt] = useState(schedule?.prompt ?? '')
  const [cronState, setCronState] = useState<CronPresetState>(() =>
    parseCronPreset(schedule?.cron ?? defaultCron),
  )
  const [agent, setAgent] = useState(schedule?.agent ?? '')
  const [model, setModel] = useState(schedule?.model ?? '')
  const [mode, setMode] = useState(schedule?.mode ?? '')
  const [newChatEachRun, setNewChatEachRun] = useState(schedule?.newChatEachRun ?? false)
  const [status, setStatus] = useState<FormStatus>(
    initialConfirmDelete && isEdit ? { kind: 'confirmDelete' } : { kind: 'idle' },
  )

  const { data: configuredAgents } = useAgents()
  const readyAgents = (configuredAgents ?? []).filter((item) => item.state === 'ready')

  const encodedProject = encodeURIComponent(projectId)
  const capabilities = useCapabilities(
    agent ? `/api/projects/${encodedProject}/capabilities?agent=${encodeURIComponent(agent)}` : null,
  )
  const models = capabilities.data?.models ?? []
  const modes = capabilities.data?.modes ?? []

  const busy = status.kind === 'saving' || status.kind === 'deleting'

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const body: ScheduleInput = {
      name: name.trim(),
      description: description.trim(),
      cron: buildCronFromPreset(cronState),
      agent,
      model: agent ? model : '',
      mode: agent ? mode : '',
      prompt: prompt.trim(),
      newChatEachRun,
      ...(isEdit ? { enabled: schedule.enabled } : {}),
    }

    setStatus({ kind: 'saving' })
    try {
      if (isEdit) {
        await apiPut<Schedule>(`/api/schedules/${schedule.id}`, body)
      } else {
        await apiPost<Schedule>(`/api/projects/${encodedProject}/schedules`, body)
      }
      onSaved()
      onClose()
    } catch (caught) {
      setStatus({ kind: 'error', message: errorMessage(caught) })
    }
  }

  const handleDelete = async () => {
    if (!schedule) return
    setStatus({ kind: 'deleting' })
    try {
      await apiDelete(`/api/schedules/${schedule.id}`)
      onSaved()
      onClose()
    } catch (caught) {
      setStatus({ kind: 'error', message: errorMessage(caught) })
    }
  }

  return (
    <Sheet title={isEdit ? 'Edit schedule' : 'New schedule'} tall onClose={onClose}>
      {status.kind === 'confirmDelete' || status.kind === 'deleting' ? (
        <div className="schedule-confirm-delete">
          <p className="schedule-confirm-text">
            Delete <strong>{schedule?.name}</strong>? Existing chats stay in your project.
          </p>
          <div className="schedule-form-actions">
            <button
              type="button"
              className="btn btn-secondary"
              disabled={busy}
              onClick={() => setStatus({ kind: 'idle' })}
            >
              Cancel
            </button>
            <button
              type="button"
              className="btn btn-danger"
              disabled={busy}
              onClick={() => void handleDelete()}
            >
              {status.kind === 'deleting' ? 'Deleting…' : 'Delete schedule'}
            </button>
          </div>
        </div>
      ) : (
        <form className="schedule-form" onSubmit={(event) => void handleSubmit(event)}>
          <div className="schedule-field">
            <label className="schedule-label" htmlFor="schedule-name">
              Name
            </label>
            <input
              id="schedule-name"
              type="text"
              className="schedule-input"
              required
              placeholder="Morning AI news"
              value={name}
              disabled={busy}
              onChange={(event) => setName(event.target.value)}
            />
          </div>

          <div className="schedule-field">
            <label className="schedule-label" htmlFor="schedule-description">
              Description (optional)
            </label>
            <input
              id="schedule-description"
              type="text"
              className="schedule-input"
              placeholder="Short summary for the list"
              value={description}
              disabled={busy}
              onChange={(event) => setDescription(event.target.value)}
            />
          </div>

          <div className="schedule-field">
            <label className="schedule-label" htmlFor="schedule-prompt">
              What should the agent do?
            </label>
            <textarea
              id="schedule-prompt"
              className="schedule-textarea"
              rows={4}
              required
              placeholder="Give me today's AI news and summarize the top 3 stories."
              value={prompt}
              disabled={busy}
              onChange={(event) => setPrompt(event.target.value)}
            />
          </div>

          <div className="schedule-field">
            <label className="schedule-label" htmlFor="schedule-preset">
              When
            </label>
            <select
              id="schedule-preset"
              className="schedule-select"
              value={cronState.preset}
              disabled={busy}
              onChange={(event) =>
                setCronState((prev) => ({
                  ...prev,
                  preset: event.target.value as CronPreset,
                }))
              }
            >
              <option value="every_n_minutes">Every N minutes</option>
              <option value="hourly">Every hour</option>
              <option value="daily">Every day</option>
              <option value="weekdays">Weekdays</option>
              <option value="weekly">Every week</option>
              <option value="monthly">Every month</option>
              <option value="custom">Custom (cron)</option>
            </select>

            {cronState.preset === 'every_n_minutes' && (
              <div className="schedule-when-row">
                <span>Every</span>
                <input
                  type="number"
                  min={1}
                  max={59}
                  aria-label="Minutes interval"
                  className="schedule-input schedule-num-input"
                  value={cronState.minutes}
                  disabled={busy}
                  onChange={(event) =>
                    setCronState((prev) => ({
                      ...prev,
                      minutes: Number(event.target.value) || 1,
                    }))
                  }
                />
                <span>minutes</span>
              </div>
            )}

            {cronState.preset === 'hourly' && (
              <div className="schedule-when-row">
                <span>At minute</span>
                <input
                  type="number"
                  min={0}
                  max={59}
                  aria-label="Minute of the hour"
                  className="schedule-input schedule-num-input"
                  value={cronState.hourMinute}
                  disabled={busy}
                  onChange={(event) =>
                    setCronState((prev) => ({
                      ...prev,
                      hourMinute: Math.min(59, Math.max(0, Number(event.target.value) || 0)),
                    }))
                  }
                />
              </div>
            )}

            {(cronState.preset === 'daily' || cronState.preset === 'weekdays') && (
              <div className="schedule-when-row">
                <span>At</span>
                <input
                  type="time"
                  aria-label="Time of day"
                  className="schedule-input schedule-time-input"
                  value={cronState.time}
                  disabled={busy}
                  onChange={(event) =>
                    setCronState((prev) => ({ ...prev, time: event.target.value || '08:00' }))
                  }
                />
              </div>
            )}

            {cronState.preset === 'weekly' && (
              <div className="schedule-when-row">
                <select
                  aria-label="Weekday"
                  className="schedule-select schedule-weekday-select"
                  value={cronState.weekday}
                  disabled={busy}
                  onChange={(event) =>
                    setCronState((prev) => ({ ...prev, weekday: Number(event.target.value) }))
                  }
                >
                  {weekdayNames.map((dayName, idx) => (
                    <option key={dayName} value={idx}>
                      {dayName}
                    </option>
                  ))}
                </select>
                <span>at</span>
                <input
                  type="time"
                  aria-label="Time of day"
                  className="schedule-input schedule-time-input"
                  value={cronState.time}
                  disabled={busy}
                  onChange={(event) =>
                    setCronState((prev) => ({ ...prev, time: event.target.value || '08:00' }))
                  }
                />
              </div>
            )}

            {cronState.preset === 'monthly' && (
              <div className="schedule-when-row">
                <span>Day</span>
                <input
                  type="number"
                  min={1}
                  max={28}
                  aria-label="Day of month"
                  className="schedule-input schedule-num-input"
                  value={cronState.monthDay}
                  disabled={busy}
                  onChange={(event) =>
                    setCronState((prev) => ({
                      ...prev,
                      monthDay: Math.min(28, Math.max(1, Number(event.target.value) || 1)),
                    }))
                  }
                />
                <span>at</span>
                <input
                  type="time"
                  aria-label="Time of day"
                  className="schedule-input schedule-time-input"
                  value={cronState.time}
                  disabled={busy}
                  onChange={(event) =>
                    setCronState((prev) => ({ ...prev, time: event.target.value || '08:00' }))
                  }
                />
              </div>
            )}

            {cronState.preset === 'custom' && (
              <div className="schedule-field">
                <input
                  type="text"
                  aria-label="Cron expression"
                  className="schedule-input schedule-mono"
                  placeholder="0 8 * * *"
                  value={cronState.customCron}
                  disabled={busy}
                  onChange={(event) =>
                    setCronState((prev) => ({ ...prev, customCron: event.target.value }))
                  }
                />
                <p className="hint">Five fields: minute hour day month weekday.</p>
              </div>
            )}
          </div>

          <div className="schedule-field">
            <label className="schedule-label" htmlFor="schedule-agent">
              Agent
            </label>
            <select
              id="schedule-agent"
              className="schedule-select"
              value={agent}
              disabled={busy}
              onChange={(event) => {
                setAgent(event.target.value)
                setModel('')
                setMode('')
              }}
            >
              <option value="">Default agent</option>
              {readyAgents.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name}
                </option>
              ))}
            </select>
          </div>

          {agent !== '' && (
            <div className="schedule-field">
              <label className="schedule-label" htmlFor="schedule-model">
                Model
              </label>
              <select
                id="schedule-model"
                className="schedule-select"
                value={model}
                disabled={busy}
                onChange={(event) => setModel(event.target.value)}
              >
                <option value="">Agent&apos;s default</option>
                {models.map((item) => (
                  <option key={item.value} value={item.value}>
                    {item.displayName}
                  </option>
                ))}
              </select>
            </div>
          )}

          {agent !== '' && modes.length > 0 && (
            <div className="schedule-field">
              <label className="schedule-label" htmlFor="schedule-mode">
                Mode
              </label>
              <select
                id="schedule-mode"
                className="schedule-select"
                value={mode}
                disabled={busy}
                onChange={(event) => setMode(event.target.value)}
              >
                <option value="">Agent&apos;s default</option>
                {modes.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.label}
                  </option>
                ))}
              </select>
            </div>
          )}

          <section className="ui-group">
            <SwitchRow
              title="Start a new chat each run"
              subtitle="Off: every run continues the same chat, so the agent can compare with earlier runs."
              checked={newChatEachRun}
              disabled={busy}
              onChange={setNewChatEachRun}
            />
          </section>

          {status.kind === 'error' && <p className="form-error">{status.message}</p>}

          <div className="schedule-form-actions">
            {isEdit && (
              <button
                type="button"
                className="btn btn-danger"
                disabled={busy}
                onClick={() => setStatus({ kind: 'confirmDelete' })}
              >
                Delete
              </button>
            )}
            <div className="schedule-form-actions-right">
              <button type="button" className="btn btn-secondary" disabled={busy} onClick={onClose}>
                Cancel
              </button>
              <button type="submit" className="btn btn-primary" disabled={busy}>
                {status.kind === 'saving' ? 'Saving…' : 'Save'}
              </button>
            </div>
          </div>
        </form>
      )}
    </Sheet>
  )
}
