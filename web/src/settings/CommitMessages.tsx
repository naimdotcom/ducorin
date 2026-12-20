import { Check, ChevronLeft } from 'lucide-react'
import { useState } from 'react'
import { apiPut, errorMessage, useApi } from '../api'
import { agentName, useAgents } from '../chat/useAgent'
import IconLink from '../components/IconLink'
import { useCapabilities } from '../live'
import type { CommitMessageSettings, Project } from '../types'
import '../pages/settings.css'
import './voiceInput.css'

export default function CommitMessages() {
  const settings = useApi<CommitMessageSettings>('/api/git/commit-message-settings')
  const agents = useAgents()
  const projects = useApi<Project[]>('/api/projects')

  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState<string>()
  const [savedNotice, setSavedNotice] = useState<string>()
  const [customModel, setCustomModel] = useState('')

  const supportedAgents = (agents.data ?? []).filter(
    (agent) =>
      agent.state !== 'removed' &&
      agent.state !== 'notInstalled' &&
      (agent.features.commitMessages || agent.protocol === 'claude' || agent.protocol === 'acp'),
  )

  const readyAgents = supportedAgents.filter((agent) => agent.state === 'ready')
  const selectedAgent = settings.data?.agent ?? ''
  const selectedModel = settings.data?.model ?? ''

  const autoAgent =
    readyAgents.find((agent) => agent.protocol === 'claude') ??
    readyAgents.find((agent) => agent.protocol === 'acp')
  const effectiveAgent =
    selectedAgent === '' ? autoAgent : supportedAgents.find((agent) => agent.id === selectedAgent)

  const firstProjectId = projects.data?.[0]?.id
  const capabilitiesPath =
    firstProjectId && effectiveAgent?.state === 'ready'
      ? `/api/projects/${encodeURIComponent(firstProjectId)}/capabilities?agent=${encodeURIComponent(effectiveAgent.id)}`
      : null
  const capabilities = useCapabilities(capabilitiesPath)
  const models = capabilities.data?.models ?? []

  const save = async (next: CommitMessageSettings, notice?: string) => {
    setSaving(true)
    setSaveError(undefined)
    setSavedNotice(undefined)
    try {
      await apiPut<CommitMessageSettings>('/api/git/commit-message-settings', next)
      settings.reload()
      setSavedNotice(notice ?? 'Saved.')
    } catch (caught) {
      setSaveError(errorMessage(caught))
    } finally {
      setSaving(false)
    }
  }

  const selectAgent = (agentId: string) => {
    if (agentId === selectedAgent) return
    void save({ agent: agentId, model: '' }, 'Agent updated.')
  }

  const selectModel = (modelValue: string) => {
    if (modelValue === selectedModel) return
    void save({ agent: selectedAgent, model: modelValue }, 'Model updated.')
  }

  const applyCustomModel = () => {
    const trimmed = customModel.trim()
    void save({ agent: selectedAgent, model: trimmed }, trimmed ? 'Model updated.' : 'Using default model.')
    setCustomModel('')
  }

  const defaultModelLabel =
    effectiveAgent?.protocol === 'claude' ? 'Default (haiku)' : 'Agent default'

  const autoSubtitle = autoAgent
    ? `Uses ${agentName(autoAgent)} automatically`
    : 'Uses the first available agent'

  return (
    <main className="page settings-page">
      <header className="page-header">
        <IconLink href="/settings" label="Settings">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Commit messages</h1>
      </header>

      <div className="settings-section-label">Agent</div>
      <section className="ui-group" role="radiogroup" aria-label="Commit message agent">
        <label className="ui-row ui-row-flush voice-row">
          <input
            className="sr-only"
            type="radio"
            name="commit-msg-agent"
            value=""
            checked={selectedAgent === ''}
            disabled={saving || !settings.data}
            onChange={() => selectAgent('')}
          />
          <div className="ui-row-main">
            <div className="ui-row-title">Auto (default)</div>
            <div className="ui-row-sub settings-wrap-sub">{autoSubtitle}</div>
          </div>
          <span
            className={`voice-radio${selectedAgent === '' ? ' is-selected' : ''}`}
            aria-hidden="true"
          >
            {selectedAgent === '' && <Check size={14} strokeWidth={2.6} />}
          </span>
        </label>

        {supportedAgents.map((agent) => {
          const isReady = agent.state === 'ready'
          const isSelected = selectedAgent === agent.id
          return (
            <label
              key={agent.id}
              className={`ui-row ui-row-flush voice-row${!isReady ? ' ui-row-dim' : ''}`}
            >
              <input
                className="sr-only"
                type="radio"
                name="commit-msg-agent"
                value={agent.id}
                checked={isSelected}
                disabled={saving || !settings.data || (!isReady && !isSelected)}
                onChange={() => selectAgent(agent.id)}
              />
              <div className="ui-row-main">
                <div className="ui-row-title">{agentName(agent)}</div>
                <div className="ui-row-sub settings-wrap-sub">
                  {isReady ? 'Runs a one-off query outside your project' : 'Turned off in Agents & hooks'}
                </div>
              </div>
              <span
                className={`voice-radio${isSelected ? ' is-selected' : ''}`}
                aria-hidden="true"
              >
                {isSelected && <Check size={14} strokeWidth={2.6} />}
              </span>
            </label>
          )
        })}
      </section>

      <div className="settings-section-label">Model</div>
      <section className="ui-group" role="radiogroup" aria-label="Commit message model">
        <label className="ui-row ui-row-flush voice-row">
          <input
            className="sr-only"
            type="radio"
            name="commit-msg-model"
            value=""
            checked={selectedModel === ''}
            disabled={saving || !settings.data}
            onChange={() => selectModel('')}
          />
          <div className="ui-row-main">
            <div className="ui-row-title">{defaultModelLabel}</div>
            <div className="ui-row-sub settings-wrap-sub">
              Fast and lightweight for short commit messages
            </div>
          </div>
          <span
            className={`voice-radio${selectedModel === '' ? ' is-selected' : ''}`}
            aria-hidden="true"
          >
            {selectedModel === '' && <Check size={14} strokeWidth={2.6} />}
          </span>
        </label>

        {models.map((model) => {
          const isSelected = selectedModel === model.value
          return (
            <label key={model.value} className="ui-row ui-row-flush voice-row">
              <input
                className="sr-only"
                type="radio"
                name="commit-msg-model"
                value={model.value}
                checked={isSelected}
                disabled={saving || !settings.data}
                onChange={() => selectModel(model.value)}
              />
              <div className="ui-row-main">
                <div className="ui-row-title">{model.displayName || model.value}</div>
                {model.description && (
                  <div className="ui-row-sub settings-wrap-sub">{model.description}</div>
                )}
              </div>
              <span
                className={`voice-radio${isSelected ? ' is-selected' : ''}`}
                aria-hidden="true"
              >
                {isSelected && <Check size={14} strokeWidth={2.6} />}
              </span>
            </label>
          )
        })}

        {selectedModel !== '' && !models.some((model) => model.value === selectedModel) && (
          <label className="ui-row ui-row-flush voice-row">
            <input
              className="sr-only"
              type="radio"
              name="commit-msg-model"
              value={selectedModel}
              checked
              readOnly
            />
            <div className="ui-row-main">
              <div className="ui-row-title">{selectedModel}</div>
              <div className="ui-row-sub settings-wrap-sub">Custom model</div>
            </div>
            <span className="voice-radio is-selected" aria-hidden="true">
              <Check size={14} strokeWidth={2.6} />
            </span>
          </label>
        )}

        <div className="settings-group-footer">
          <form
            className="settings-form"
            onSubmit={(event) => {
              event.preventDefault()
              applyCustomModel()
            }}
          >
            <input
              type="text"
              className="settings-input"
              placeholder="Custom model ID (optional)"
              aria-label="Custom model ID"
              value={customModel}
              disabled={saving || !settings.data}
              onChange={(event) => setCustomModel(event.target.value)}
            />
            <button
              type="submit"
              className="btn btn-secondary btn-block"
              disabled={saving || !settings.data || customModel.trim() === ''}
            >
              Use custom model
            </button>
          </form>
        </div>
      </section>

      {capabilities.loading && effectiveAgent?.state === 'ready' && (
        <p className="hint settings-row-message">Loading models…</p>
      )}
      {(saveError || settings.error) && (
        <p className="form-error settings-row-message">{saveError ?? settings.error?.message}</p>
      )}
      {savedNotice && <p className="form-success settings-row-message">{savedNotice}</p>}
      <p className="hint settings-row-message">
        Runs a quick one-off query in a temporary folder so it never appears in your projects. Uses
        staged changes when available, or unstaged changes otherwise.
      </p>
    </main>
  )
}
