import { ChevronLeft, Copy, Check } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'wouter'
import { apiPost, apiPut, errorMessage, useApi } from '../api'
import IconLink from '../components/IconLink'
import { formatAgo, formatDate } from '../format'
import { useLiveChanges } from '../live'
import { Switch } from '../settings/Switch'
import type { Schedule, ScheduleInput } from '../types'
import { describeCron } from './scheduleCron'
import ScheduleForm from './ScheduleForm'
import './schedules.css'

type SchedulesResponse = {
  schedules: Schedule[]
  filePath: string
  fileProblem?: string
}

type SkillStatus = {
  installed: boolean
  path: string
  instructions: string
}

type SheetState =
  | { kind: 'closed' }
  | { kind: 'new' }
  | { kind: 'edit'; schedule: Schedule; confirmDelete?: boolean }

type ActionStatus =
  | { kind: 'idle' }
  | { kind: 'busy'; id: string }
  | { kind: 'error'; message: string }

export default function Schedules({ projectId }: { projectId: string }) {
  const encodedProject = encodeURIComponent(projectId)
  const schedulesApi = useApi<SchedulesResponse>(`/api/projects/${encodedProject}/schedules`)
  const skillApi = useApi<SkillStatus>('/api/schedules/skill')
  useLiveChanges(schedulesApi.reload, (change) => change.project === projectId)

  const [sheet, setSheet] = useState<SheetState>({ kind: 'closed' })
  const [action, setAction] = useState<ActionStatus>({ kind: 'idle' })
  const [showInstructions, setShowInstructions] = useState(false)
  const [copied, setCopied] = useState(false)

  const allSchedules = schedulesApi.data?.schedules ?? []
  const fileProblem = schedulesApi.data?.fileProblem
  const waiting = allSchedules.filter((item) => item.source === 'file' && !item.approved)
  const activeList = allSchedules.filter((item) => !(item.source === 'file' && !item.approved))

  const runAction = async (id: string, fn: () => Promise<void>) => {
    setAction({ kind: 'busy', id })
    try {
      await fn()
      setAction({ kind: 'idle' })
    } catch (caught) {
      setAction({ kind: 'error', message: errorMessage(caught) })
    }
  }

  const approveSchedule = (schedule: Schedule) =>
    void runAction(`approve:${schedule.id}`, async () => {
      await apiPost<Schedule>(`/api/schedules/${schedule.id}/approve`, {})
      schedulesApi.reload()
    })

  const toggleEnabled = (schedule: Schedule, next: boolean) =>
    void runAction(`toggle:${schedule.id}`, async () => {
      if (schedule.source === 'file') {
        await apiPut<Schedule>(`/api/schedules/${schedule.id}`, { enabled: next })
      } else {
        const body: ScheduleInput = {
          name: schedule.name,
          description: schedule.description,
          cron: schedule.cron,
          agent: schedule.agent,
          model: schedule.model,
          mode: schedule.mode,
          prompt: schedule.prompt,
          newChatEachRun: schedule.newChatEachRun,
          enabled: next,
        }
        await apiPut<Schedule>(`/api/schedules/${schedule.id}`, body)
      }
      schedulesApi.reload()
    })

  const runNow = (schedule: Schedule) =>
    void runAction(`run:${schedule.id}`, async () => {
      await apiPost<Schedule>(`/api/schedules/${schedule.id}/run`, {})
      schedulesApi.reload()
    })

  const installSkill = () =>
    void runAction('install-skill', async () => {
      await apiPost<SkillStatus>('/api/schedules/skill', {})
      skillApi.reload()
    })

  const copyInstructions = async () => {
    const text = skillApi.data?.instructions ?? ''
    if (!text) return
    try {
      await navigator.clipboard.writeText(text)
      setCopied(true)
    } catch (caught) {
      setAction({ kind: 'error', message: errorMessage(caught) })
    }
  }

  const isBusy = action.kind === 'busy'

  return (
    <main className="page schedules-page">
      <header className="page-header">
        <IconLink href={`/p/${encodedProject}`} label="Back">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Schedules</h1>
        <button
          type="button"
          className="btn btn-primary btn-sm"
          onClick={() => setSheet({ kind: 'new' })}
        >
          New schedule
        </button>
      </header>

      <p className="hint schedules-intro">
        Run an agent here on a timetable, like every morning at 8:00. Each schedule keeps its runs in one chat.
      </p>

      {schedulesApi.error && <p className="form-error schedules-message">{errorMessage(schedulesApi.error)}</p>}
      {fileProblem && <p className="form-error schedules-message">{fileProblem}</p>}
      {action.kind === 'error' && <p className="form-error schedules-message">{action.message}</p>}

      {waiting.length > 0 && (
        <>
          <div className="section-label">Waiting for approval</div>
          <section className="ui-group" aria-label="Waiting for approval">
            {waiting.map((schedule) => (
              <div key={schedule.id} className="ui-row ui-row-flush schedule-row">
                <div className="ui-row-main schedule-row-main">
                  <div className="schedule-row-top">
                    <span className="ui-row-title">{schedule.name}</span>
                    <span className="source-badge">From .tether/schedules.json</span>
                  </div>
                  <div className="ui-row-sub">{describeCron(schedule.cron)}</div>
                  <p className="schedule-prompt clamp-2">{schedule.prompt}</p>
                  <div className="schedule-approve-bar">
                    <button
                      type="button"
                      className="btn btn-primary btn-sm"
                      disabled={isBusy}
                      onClick={() => approveSchedule(schedule)}
                    >
                      {action.kind === 'busy' && action.id === `approve:${schedule.id}`
                        ? 'Approving…'
                        : 'Approve'}
                    </button>
                    <span className="hint">It won&apos;t run until you approve it.</span>
                  </div>
                </div>
              </div>
            ))}
          </section>
        </>
      )}

      {schedulesApi.data && allSchedules.length === 0 ? (
        <section className="ui-group schedules-empty" aria-label="No schedules">
          <p className="hint">No schedules yet.</p>
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => setSheet({ kind: 'new' })}
          >
            New schedule
          </button>
        </section>
      ) : (
        activeList.length > 0 && (
          <>
            <div className="section-label">Schedules</div>
            <section className="ui-group" aria-label="Schedules">
              {activeList.map((schedule) => {
                const isApp = schedule.source === 'app'
                const runningNow = action.kind === 'busy' && action.id === `run:${schedule.id}`
                const toggling = action.kind === 'busy' && action.id === `toggle:${schedule.id}`
                return (
                  <div key={schedule.id} className="ui-row ui-row-flush schedule-row">
                    <div className="ui-row-main schedule-row-main">
                      <div className="schedule-row-header">
                        {isApp ? (
                          <button
                            type="button"
                            className="schedule-row-tap"
                            onClick={() => setSheet({ kind: 'edit', schedule })}
                          >
                            <div className="ui-row-title">{schedule.name}</div>
                            <div className="ui-row-sub schedule-meta">
                              {describeCron(schedule.cron)}
                            </div>
                          </button>
                        ) : (
                          <div className="schedule-row-static">
                            <div className="schedule-row-top">
                              <span className="ui-row-title">{schedule.name}</span>
                              <span className="source-badge">From .tether/schedules.json</span>
                            </div>
                            <div className="ui-row-sub schedule-meta">
                              {describeCron(schedule.cron)}
                            </div>
                          </div>
                        )}
                        <Switch
                          checked={schedule.enabled}
                          disabled={toggling}
                          label={`Enable ${schedule.name}`}
                          onChange={(next) => toggleEnabled(schedule, next)}
                        />
                      </div>

                      {schedule.nextRunAt && (
                        <div className="ui-row-sub schedule-meta">
                          Next: {formatDate(schedule.nextRunAt)}
                        </div>
                      )}
                      {schedule.lastRunAt && (
                        <div className="ui-row-sub schedule-meta">
                          {schedule.lastResult || 'Ran'} · {formatAgo(schedule.lastRunAt)}
                        </div>
                      )}

                      <div className="chips-row schedule-actions">
                        <button
                          type="button"
                          className="chip chip-sm"
                          disabled={isBusy}
                          onClick={() => runNow(schedule)}
                        >
                          {runningNow ? 'Running…' : 'Run now'}
                        </button>
                        {schedule.chatId && (
                          <Link
                            className="chip chip-sm"
                            href={`/p/${encodedProject}/s/${encodeURIComponent(schedule.chatId)}`}
                          >
                            Open chat
                          </Link>
                        )}
                        {isApp && (
                          <button
                            type="button"
                            className="chip chip-sm schedule-delete-chip"
                            disabled={isBusy}
                            onClick={() =>
                              setSheet({ kind: 'edit', schedule, confirmDelete: true })
                            }
                          >
                            Delete
                          </button>
                        )}
                      </div>
                    </div>
                  </div>
                )
              })}
            </section>
          </>
        )
      )}

      <div className="section-label">Let your agent make schedules</div>
      <section className="ui-group schedules-skill-card" aria-label="Let your agent make schedules">
        <p className="hint schedules-skill-text">
          Ask your coding agent, for example: &quot;Every morning at 8, give me the AI news.&quot; It writes the schedule into .tether/schedules.json, and it appears here for you to approve.
        </p>

        {skillApi.data && !skillApi.data.installed && (
          <div>
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              disabled={isBusy}
              onClick={installSkill}
            >
              {action.kind === 'busy' && action.id === 'install-skill'
                ? 'Installing…'
                : 'Install for Claude Code'}
            </button>
          </div>
        )}

        {skillApi.data?.installed && (
          <p className="schedules-installed-note">
            <span>Installed</span>
            {skillApi.data.path && (
              <>
                {' · '}
                <code className="schedules-path-code">{skillApi.data.path}</code>
              </>
            )}
          </p>
        )}

        {skillApi.data?.instructions && (
          <div className="schedules-instructions-wrap">
            <button
              type="button"
              className="link-button align-start"
              onClick={() => {
                setShowInstructions((prev) => !prev)
                setCopied(false)
              }}
            >
              {showInstructions
                ? 'Hide instructions for other agents'
                : 'Show instructions for other agents'}
            </button>

            {showInstructions && (
              <div className="schedules-instructions-box">
                <div className="schedules-instructions-head">
                  <button
                    type="button"
                    className="btn btn-secondary btn-sm"
                    onClick={() => void copyInstructions()}
                  >
                    {copied ? (
                      <>
                        <Check size={14} strokeWidth={2.2} aria-hidden="true" />
                        <span>Copied</span>
                      </>
                    ) : (
                      <>
                        <Copy size={14} strokeWidth={2} aria-hidden="true" />
                        <span>Copy</span>
                      </>
                    )}
                  </button>
                </div>
                <pre className="schedules-instructions-pre">{skillApi.data.instructions}</pre>
              </div>
            )}
          </div>
        )}
      </section>

      {sheet.kind !== 'closed' && (
        <ScheduleForm
          projectId={projectId}
          schedule={sheet.kind === 'edit' ? sheet.schedule : null}
          initialConfirmDelete={sheet.kind === 'edit' ? Boolean(sheet.confirmDelete) : false}
          onClose={() => setSheet({ kind: 'closed' })}
          onSaved={schedulesApi.reload}
        />
      )}
    </main>
  )
}
