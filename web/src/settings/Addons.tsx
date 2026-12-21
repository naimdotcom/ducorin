import { Check, ChevronLeft, ChevronRight, ListChecks, Plus, RotateCcw, Trash2, Upload } from 'lucide-react'
import { useRef, useState, type ChangeEvent } from 'react'
import { apiDelete, apiPost, apiPut, errorMessage, useApi } from '../api'
import Sheet from '../chat/Sheet'
import { claudeAgentId, useAgent, useAgents } from '../chat/useAgent'
import AgentBadge from '../components/AgentBadge'
import IconLink from '../components/IconLink'
import SetupChecklist from '../components/SetupChecklist'
import StatusDot from '../components/StatusDot'
import { useAttention } from '../live'
import type { DiagnosticCheckSummary, DiagnosticsSummary } from '../types'
import ClaudeCode from './ClaudeCode'
import { Switch } from './Switch'
import '../pages/settings.css'
import './addons.css'

type Addon = {
  id: string
  name: string
  protocol: string
  builtin: boolean
  enabled: boolean
  removed: boolean
  problem?: string
  installed: boolean
  programPath?: string
  commandLine?: string
  installHelp?: string
  notes?: string
  unavailableFeatures?: string[]
}

type Draft =
  | { kind: 'closed' }
  | { kind: 'editing'; manifest: string; fileName?: string; showPaste?: boolean; error?: string }
  | { kind: 'checking'; manifest: string; fileName?: string }
  | { kind: 'confirming'; manifest: string; fileName?: string; addon: Addon; error?: string }
  | { kind: 'adding'; manifest: string; fileName?: string; addon: Addon }

type LoginSession = { id: number; method: 'password' | 'totp' | 'local' }

function countRunningByAgent(attention: ReturnType<typeof useAttention>['data']): Map<string, number> {
  const counts = new Map<string, number>()
  if (!attention) return counts
  for (const [key, isDucorin] of Object.entries(attention.ducorin)) {
    if (!isDucorin) continue
    const status = attention.sessions[key]
    if (status !== 'working' && status !== 'needs_you') continue
    const agentId = attention.runs[key]?.agent || claudeAgentId
    counts.set(agentId, (counts.get(agentId) ?? 0) + 1)
  }
  return counts
}

function summarizeChecklist(
  checks: DiagnosticCheckSummary[] | undefined,
  sessions: LoginSession[] | undefined,
  agentsReady: boolean,
  local: boolean,
): string {
  if (!checks || !sessions) return 'View connection and setup steps'
  const byId = (id: string) => checks.find((check) => check.id === id)?.status === 'ok'
  const phoneSignedIn = !local || sessions.some((session) => session.method !== 'local')
  const items = [
    agentsReady,
    byId('tailscale'),
    byId('certificate'),
    phoneSignedIn,
    byId('push_subscriptions'),
  ]
  const done = items.filter(Boolean).length
  return `${done} of ${items.length} done`
}

export default function Addons({ local }: { local: boolean }) {
  const addons = useApi<Addon[]>(local ? '/api/addons' : null)
  const agents = useAgents()
  const claude = useAgent(claudeAgentId)
  const attention = useAttention()
  const prompt = useApi<{ prompt: string }>(local ? '/api/addons/prompt' : null)
  const diagnostics = useApi<DiagnosticsSummary>('/api/diagnostics')
  const sessions = useApi<LoginSession[]>('/api/auth/sessions')

  const [draft, setDraft] = useState<Draft>({ kind: 'closed' })
  const [checklistOpen, setChecklistOpen] = useState(false)
  const [failure, setFailure] = useState('')
  const [copied, setCopied] = useState(false)
  const fileInputRef = useRef<HTMLInputElement>(null)

  const runningCounts = countRunningByAgent(attention.data)
  const activeList = (addons.data ?? []).filter((addon) => !addon.removed)
  const removedList = (addons.data ?? []).filter((addon) => addon.removed)
  const agentsReady = (agents.data ?? []).some((agent) => agent.state === 'ready')

  const change = async (request: () => Promise<unknown>) => {
    setFailure('')
    try {
      await request()
      addons.reload()
      agents.reload()
    } catch (caught) {
      setFailure(errorMessage(caught))
    }
  }

  const checkManifest = async (manifest: string, fileName?: string) => {
    setDraft({ kind: 'checking', manifest, fileName })
    try {
      const addon = await apiPost<Addon>('/api/addons/check', { manifest })
      setDraft({ kind: 'confirming', manifest, fileName, addon })
    } catch (caught) {
      setDraft({ kind: 'editing', manifest, fileName, showPaste: !fileName, error: errorMessage(caught) })
    }
  }

  const readFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    const text = await file.text()
    await checkManifest(text, file.name)
  }

  const add = async (manifest: string, addon: Addon, fileName?: string) => {
    setDraft({ kind: 'adding', manifest, fileName, addon })
    try {
      await apiPost('/api/addons', { manifest })
      setDraft({ kind: 'closed' })
      addons.reload()
      agents.reload()
    } catch (caught) {
      setDraft({ kind: 'confirming', manifest, fileName, addon, error: errorMessage(caught) })
    }
  }

  const copyPrompt = async () => {
    try {
      await navigator.clipboard.writeText(prompt.data?.prompt ?? '')
      setCopied(true)
    } catch (caught) {
      setFailure(errorMessage(caught))
    }
  }

  const closeSheet = () => setDraft({ kind: 'closed' })

  const checklistSubtitle = summarizeChecklist(diagnostics.data?.checks, sessions.data, agentsReady, local)

  return (
    <main className="page settings-page">
      <header className="page-header addons-header">
        <IconLink href="/settings" label="Settings">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <div className="addons-header-text">
          <h1>Agents</h1>
          <div className="addons-header-sub">Choose what runs on your computer</div>
        </div>
        {local && (
          <button
            type="button"
            className="icon-button"
            aria-label="Add an agent"
            title="Add an agent"
            onClick={() => setDraft({ kind: 'editing', manifest: '' })}
          >
            <Plus size={22} strokeWidth={1.9} aria-hidden="true" />
          </button>
        )}
      </header>

      <div className="settings-section-label">Installed</div>
      <section className="ui-group" aria-label="Installed agents">
        {local ? (
          <>
            {addons.loading && !addons.data && (
              <div className="ui-row ui-row-flush">
                <span className="ui-row-sub">Loading agents…</span>
              </div>
            )}
            {addons.error && (
              <p className="form-error settings-row-message">{addons.error.message}</p>
            )}
            {activeList.map((addon) => {
              const running = runningCounts.get(addon.id) ?? 0
              const metaParts = [addon.commandLine, addon.problem || (!addon.installed ? 'Not installed' : undefined)]
                .filter(Boolean)
                .join(' · ')
              const statusText = addon.problem
                ? 'Problem'
                : !addon.installed
                  ? 'Not installed'
                  : running > 0
                    ? `${running} running`
                    : 'Idle'

              return (
                <div className="ui-row addon-list-row" key={addon.id}>
                  <AgentBadge agent={addon.id} size={44} />
                  <div className="ui-row-main">
                    <div className="ui-row-title">{addon.name}</div>
                    {metaParts && (
                      <div className="ui-row-sub addon-command">{metaParts}</div>
                    )}
                    <div className="addon-status-row">
                      {!addon.problem && addon.installed ? (
                        <span className={`status-label ${running > 0 ? 'status-label-working' : 'status-label-idle'}`}>
                          <StatusDot status={running > 0 ? 'working' : 'idle'} showIdle size="sm" decorative />
                          <span>{statusText}</span>
                        </span>
                      ) : (
                        <span className="addon-problem-text">{statusText}</span>
                      )}
                      {!addon.installed && addon.installHelp && (
                        <a
                          className="link-button addon-inline-link"
                          href={addon.installHelp}
                          target="_blank"
                          rel="noreferrer"
                        >
                          How to install
                        </a>
                      )}
                      {!addon.builtin && (
                        <button
                          type="button"
                          className="addon-remove-btn"
                          onClick={() => void change(() => apiDelete(`/api/addons/${addon.id}`))}
                          aria-label={`Remove ${addon.name}`}
                          title="Remove"
                        >
                          <Trash2 size={13} strokeWidth={1.9} aria-hidden="true" />
                          <span>Remove</span>
                        </button>
                      )}
                      {addon.builtin && (
                        <button
                          type="button"
                          className="addon-remove-btn"
                          onClick={() => void change(() => apiDelete(`/api/addons/${addon.id}`))}
                          aria-label={`Remove ${addon.name}`}
                          title="Remove"
                        >
                          Remove
                        </button>
                      )}
                    </div>
                    {addon.unavailableFeatures && addon.unavailableFeatures.length > 0 && (
                      <div className="ui-row-sub settings-wrap-sub">
                        Not available yet: {addon.unavailableFeatures.join(', ')}
                      </div>
                    )}
                  </div>
                  {!addon.problem && (
                    <Switch
                      checked={addon.enabled}
                      label={`Turn ${addon.name} ${addon.enabled ? 'off' : 'on'}`}
                      onChange={(checked) =>
                        void change(() => apiPut(`/api/addons/${addon.id}`, { enabled: checked }))
                      }
                    />
                  )}
                </div>
              )
            })}
          </>
        ) : (
          <>
            {(agents.data ?? [])
              .filter((agent) => agent.state !== 'removed')
              .map((agent) => {
                const running = runningCounts.get(agent.id) ?? 0
                return (
                  <div className="ui-row addon-list-row" key={agent.id}>
                    <AgentBadge agent={agent.id} size={44} />
                    <div className="ui-row-main">
                      <div className="ui-row-title">{agent.name}</div>
                      <div className="addon-status-row">
                        <span className={`status-label ${running > 0 ? 'status-label-working' : 'status-label-idle'}`}>
                          <StatusDot status={running > 0 ? 'working' : 'idle'} showIdle size="sm" decorative />
                          <span>
                            {agent.state === 'off'
                              ? 'Off'
                              : agent.state === 'notInstalled'
                                ? 'Not installed'
                                : running > 0
                                  ? `${running} running`
                                  : 'Idle'}
                          </span>
                        </span>
                      </div>
                    </div>
                  </div>
                )
              })}
          </>
        )}
      </section>

      <p className="addons-note">
        {local
          ? 'Turned-off agents are hidden from filters and New chat. Running chats keep going.'
          : 'Manage, add or remove agents on your computer.'}
      </p>

      {failure && <p className="form-error addons-failure">{failure}</p>}

      {local && (
        <button
          type="button"
          className="btn btn-secondary btn-block addons-add-btn"
          onClick={() => setDraft({ kind: 'editing', manifest: '' })}
        >
          <Plus size={18} strokeWidth={2} aria-hidden="true" />
          <span>Add an agent</span>
        </button>
      )}

      {local && removedList.length > 0 && (
        <>
          <div className="settings-section-label">Removed</div>
          <section className="ui-group" aria-label="Removed agents">
            {removedList.map((addon) => (
              <div className="ui-row" key={addon.id}>
                <AgentBadge agent={addon.id} size={44} className="ui-row-dim" />
                <div className="ui-row-main">
                  <div className="ui-row-title">{addon.name}</div>
                  <div className="ui-row-sub">Removed</div>
                </div>
                <button
                  type="button"
                  className="btn btn-secondary btn-sm"
                  onClick={() => void change(() => apiPost(`/api/addons/${addon.id}/restore`, {}))}
                >
                  <RotateCcw size={14} strokeWidth={2} aria-hidden="true" />
                  <span>Restore</span>
                </button>
              </div>
            ))}
          </section>
        </>
      )}

      <div className="settings-section-label">Setup</div>
      <section className="ui-group" aria-label="Setup">
        <ClaudeCode local={local} active={claude.kind === 'ready'} />
        <button
          type="button"
          className="ui-row"
          aria-expanded={checklistOpen}
          onClick={() => setChecklistOpen((open) => !open)}
        >
          <span className="ui-row-icon" aria-hidden="true">
            <ListChecks size={20} strokeWidth={1.8} />
          </span>
          <div className="ui-row-main">
            <div className="ui-row-title">Setup checklist</div>
            <div className="ui-row-sub">{checklistSubtitle}</div>
          </div>
          <ChevronRight
            size={18}
            strokeWidth={1.8}
            className={`ui-row-chevron addons-chevron${checklistOpen ? ' is-open' : ''}`}
            aria-hidden="true"
          />
        </button>
      </section>

      {checklistOpen && (
        <div className="settings-checklist-wrap">
          <SetupChecklist local={local} alwaysShow />
        </div>
      )}

      {draft.kind !== 'closed' && (
        <Sheet title="Add an agent" onClose={closeSheet}>
          <div className="addon-sheet-body">
            <input
              ref={fileInputRef}
              className="sr-only"
              type="file"
              accept=".json,application/json"
              onChange={(event) => void readFile(event)}
              aria-label="Choose manifest file"
            />
            <button
              type="button"
              className="addon-dropzone"
              disabled={draft.kind === 'checking' || draft.kind === 'adding'}
              onClick={() => fileInputRef.current?.click()}
            >
              <Upload size={24} strokeWidth={1.8} aria-hidden="true" />
              <strong className="addon-dropzone-title">
                {draft.kind === 'checking' ? 'Checking manifest…' : 'Choose manifest file'}
              </strong>
              <span className="addon-dropzone-sub">
                {draft.fileName ? draft.fileName : "agent.json from the agent's docs"}
              </span>
            </button>

            {(draft.kind === 'confirming' || draft.kind === 'adding') && (
              <div className="addon-preview-card">
                <div className="addon-preview-head">
                  <AgentBadge agent={draft.addon.id} size={44} />
                  <div className="ui-row-main">
                    <div className="ui-row-title">{draft.addon.name}</div>
                    <div className="ui-row-sub">
                      {draft.fileName ? `Found in ${draft.fileName}` : 'Manifest checked'}
                    </div>
                  </div>
                </div>
                <div className="addon-preview-grid">
                  <div>
                    <div className="addon-preview-label">Command</div>
                    <div className="addon-preview-code">{draft.addon.commandLine || draft.addon.protocol}</div>
                  </div>
                  <div>
                    <div className="addon-preview-label">Version check</div>
                    <div className={`addon-preview-check${draft.addon.installed ? ' is-ok' : ''}`}>
                      {draft.addon.installed ? (
                        <>
                          <Check size={14} strokeWidth={2.5} aria-hidden="true" />
                          <span>installed</span>
                        </>
                      ) : (
                        <span>not installed yet</span>
                      )}
                    </div>
                  </div>
                </div>
                {draft.addon.programPath && (
                  <div className="addon-preview-path">{draft.addon.programPath}</div>
                )}
                <p className="hint addon-preview-note">
                  {draft.addon.protocol === 'command'
                    ? 'This agent cannot ask you before it runs tools. Add it only if you trust this manifest.'
                    : 'Ducorin can only ask you about what the agent asks about. Add it only if you trust this manifest.'}
                </p>
                {draft.addon.unavailableFeatures && draft.addon.unavailableFeatures.length > 0 && (
                  <p className="hint addon-preview-note">
                    Not available yet: {draft.addon.unavailableFeatures.join(', ')}
                  </p>
                )}
              </div>
            )}

            {draft.kind === 'editing' && (
              <div className="addon-paste-wrap">
                {!draft.showPaste ? (
                  <button
                    type="button"
                    className="addon-text-action"
                    onClick={() => setDraft({ ...draft, showPaste: true })}
                  >
                    Or paste manifest JSON directly
                  </button>
                ) : (
                  <>
                    <textarea
                      className="addon-text"
                      rows={7}
                      placeholder="Paste agent.json here"
                      value={draft.manifest}
                      onChange={(event) => setDraft({ ...draft, manifest: event.target.value, fileName: undefined })}
                      aria-label="Add-on JSON"
                    />
                    <button
                      type="button"
                      className="btn btn-secondary btn-block"
                      disabled={draft.manifest.trim() === ''}
                      onClick={() => void checkManifest(draft.manifest)}
                    >
                      Check manifest
                    </button>
                  </>
                )}
              </div>
            )}

            {(draft.kind === 'editing' || draft.kind === 'confirming') && draft.error && (
              <p className="form-error">{draft.error}</p>
            )}

            {(draft.kind === 'confirming' || draft.kind === 'adding') && (
              <button
                type="button"
                className="btn btn-primary btn-block addon-confirm-btn"
                disabled={draft.kind === 'adding'}
                onClick={() => void add(draft.manifest, draft.addon, draft.fileName)}
              >
                {draft.kind === 'adding' ? 'Adding…' : `Add ${draft.addon.name}`}
              </button>
            )}

            <button
              type="button"
              className="addon-text-action"
              onClick={() => void copyPrompt()}
              disabled={!prompt.data}
            >
              {copied ? 'Prompt copied to clipboard' : 'Or copy a prompt for your AI to make the manifest'}
            </button>
          </div>
        </Sheet>
      )}
    </main>
  )
}
