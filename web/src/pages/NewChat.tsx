import { ChevronDown, FileText, Folder, Sparkles, X } from 'lucide-react'
import { useState } from 'react'
import { useLocation } from 'wouter'
import { apiPost, useApi } from '../api'
import '../chat/chat.css'
import Composer from '../chat/Composer'
import PromptsSheet, { type SavedPrompt } from '../chat/PromptsSheet'
import {
  defaultSettings,
  effortLabel,
  loadNewChatAgent,
  loadNewChatSettings,
  modelLabel,
  modelValue,
  offeredModes,
  saveNewChatAgent,
  saveNewChatSettings,
  selectedModel,
} from '../chat/runSettings'
import Sheet, { SheetOption } from '../chat/Sheet'
import { offers, useAgents } from '../chat/useAgent'
import NoAgent from '../components/NoAgent'
import DrawerButton from '../components/DrawerButton'
import IconLink from '../components/IconLink'
import type { Capabilities, OutgoingMessage, Project, RunSettings } from '../types'
import './newChat.css'

type PickerPanel = 'none' | 'project' | 'model' | 'prompts'

export default function NewChat({ projectId }: { projectId: string }) {
  const projectPath = `/p/${encodeURIComponent(projectId)}`
  const draftKey = `tether.draft.${projectId}/new`
  const projects = useApi<Project[]>('/api/projects')
  const prompts = useApi<SavedPrompt[]>('/api/prompts')
  const project = projects.data?.find((each) => each.id === projectId)
  const agents = (useAgents().data ?? []).filter((each) => each.state === 'ready')
  const [picked, setPicked] = useState<string>()
  const wanted = picked ?? loadNewChatAgent(projectId)
  const agent = agents.find((each) => each.id === wanted) ?? agents.find((each) => each.default)
  const [edited, setEdited] = useState<Record<string, RunSettings>>({})
  const settings = agent ? (edited[agent.id] ?? loadNewChatSettings(agent.id)) : defaultSettings
  const capabilities = useApi<Capabilities>(
    agent ? `/api/projects/${encodeURIComponent(projectId)}/capabilities?agent=${encodeURIComponent(agent.id)}` : null,
  )
  const [panel, setPanel] = useState<PickerPanel>('none')
  const [draftRevision, setDraftRevision] = useState(0)
  const [, navigate] = useLocation()

  const submit = async (message: OutgoingMessage) => {
    const created = await apiPost<{ sessionId: string }>(`/api/projects/${encodeURIComponent(projectId)}/sessions`, { ...message, settings: { ...settings, agent: agent?.id } })
    navigate(`${projectPath}/s/${encodeURIComponent(created.sessionId)}`, { replace: true })
  }

  const changeSettings = async (next: RunSettings) => {
    if (!agent) return
    setEdited((before) => ({ ...before, [agent.id]: next }))
    saveNewChatSettings(agent.id, next)
  }

  const updateSettings = (patch: Partial<RunSettings>) => {
    void changeSettings({ ...settings, ...patch })
  }

  const insertPromptIntoDraft = (body: string) => {
    const current = localStorage.getItem(draftKey) ?? ''
    const next = current === '' ? body : `${current}\n${body}`
    localStorage.setItem(draftKey, next)
    setDraftRevision((rev) => rev + 1)
  }

  const models = capabilities.data?.models
  const selected = selectedModel(models, settings.model)
  const effortChoices = agent?.features.effort?.choices ?? []
  // A command agent's levels are in its file and apply to every model, or to none at all.
  const efforts =
    agent?.protocol === 'command'
      ? effortChoices.map((choice) => choice.id)
      : selected?.supportedEffortLevels?.length
        ? selected.supportedEffortLevels
        : ['low', 'medium', 'high']
  const modeChoices = capabilities.data?.modes ?? agent?.features.modes?.choices ?? []
  const effectiveMode = settings.mode || (modeChoices[0]?.id ?? 'default')
  const modeSegments = offeredModes(modeChoices, selected, settings.mode)

  return (
    <main className="page chat-page">
      <header className="page-header">
        <DrawerButton />
        <IconLink href={projectPath} label="Close">
          <X size={22} strokeWidth={1.8} aria-hidden="true" />
        </IconLink>
        <h1>New chat</h1>
        <button
          type="button"
          className="icon-button"
          onClick={() => setPanel('prompts')}
          aria-label="Saved prompts"
          title="Saved prompts"
        >
          <FileText size={22} strokeWidth={1.8} aria-hidden="true" />
        </button>
      </header>

      <div className="new-chat-body">
        <div className="new-chat-section-label">Project</div>
        <button type="button" className="new-chat-card" onClick={() => setPanel('project')}>
          <Folder size={22} strokeWidth={1.8} aria-hidden="true" />
          <div className="new-chat-card-text">
            <div className="new-chat-card-title">{project?.name ?? 'Select project'}</div>
            {project?.path && <div className="new-chat-card-sub">{project.path}</div>}
          </div>
          <ChevronDown size={18} strokeWidth={1.8} aria-hidden="true" />
        </button>

        {agents.length > 1 && (
          <>
            <div className="new-chat-section-label">Agent</div>
            <div className="new-chat-segmented" role="group" aria-label="Agent">
              {agents.map((each) => (
                <button
                  key={each.id}
                  type="button"
                  className={`new-chat-segment${agent?.id === each.id ? ' new-chat-segment-active' : ''}`}
                  aria-pressed={agent?.id === each.id}
                  onClick={() => {
                    setPicked(each.id)
                    saveNewChatAgent(projectId, each.id)
                  }}
                >
                  {each.name}
                </button>
              ))}
            </div>
          </>
        )}

        <NoAgent />
        {agent && <div className="new-chat-section-label">Model · Effort · Permissions</div>}
        <div className="new-chat-stack">
          {agent && offers(agent, 'models') && (
            <button type="button" className="new-chat-card new-chat-card-tall" onClick={() => setPanel('model')}>
              <Sparkles size={20} strokeWidth={1.8} aria-hidden="true" />
              <div className="new-chat-card-text">
                <div className="new-chat-card-title new-chat-card-title-bold">{modelLabel(settings, models)}</div>
                <div className="new-chat-card-sub">
                  {selected?.description ? `${selected.description} · ` : ''}
                  {models ? `${models.length} models available` : 'Tap to choose model'}
                </div>
              </div>
              <ChevronDown size={18} strokeWidth={1.8} aria-hidden="true" />
            </button>
          )}

          {agent && offers(agent, 'effort') && (
            <div className="new-chat-segmented" role="group" aria-label="Effort">
              {efforts.map((effort) => {
                const active = settings.effort === effort
                return (
                  <button
                    key={effort}
                    type="button"
                    className={`new-chat-segment${active ? ' new-chat-segment-active' : ''}`}
                    aria-pressed={active}
                    onClick={() => updateSettings({ effort: active ? '' : effort })}
                  >
                    {effortLabel(effort, effortChoices)}
                  </button>
                )
              })}
            </div>
          )}

          {agent && offers(agent, 'modes') && (
            <div className="new-chat-segmented" role="group" aria-label="Permissions">
              {modeSegments.map((mode) => {
                const active = effectiveMode === mode.id
                return (
                  <button
                    key={mode.id}
                    type="button"
                    className={`new-chat-segment${active ? ' new-chat-segment-active' : ''}`}
                    aria-pressed={active}
                    onClick={() => updateSettings({ mode: mode.id })}
                  >
                    {mode.label}
                  </button>
                )
              })}
            </div>
          )}
        </div>

        <div className="new-chat-section-label">Saved prompts</div>
        <div className="new-chat-prompts-card">
          {prompts.data && prompts.data.length > 0 ? (
            prompts.data.slice(0, 5).map((prompt) => (
              <button
                key={prompt.id}
                type="button"
                className="new-chat-prompt-row"
                onClick={() => insertPromptIntoDraft(prompt.body)}
              >
                <FileText size={18} strokeWidth={1.8} aria-hidden="true" />
                <span className="new-chat-prompt-title">{prompt.title}</span>
              </button>
            ))
          ) : (
            <button
              type="button"
              className="new-chat-prompt-row new-chat-prompt-row-muted"
              onClick={() => setPanel('prompts')}
            >
              <FileText size={18} strokeWidth={1.8} aria-hidden="true" />
              <span className="new-chat-prompt-title">
                {prompts.loading ? 'Loading saved prompts…' : 'Create or manage saved prompts'}
              </span>
            </button>
          )}
        </div>
      </div>

      {agent && (
        <footer className="chat-footer">
          <Composer
            key={`${draftKey}:${draftRevision}`}
            projectId={projectId}
            agent={agent}
            draftKey={draftKey}
            settings={settings}
            status={undefined}
            notes={[]}
            blocked={false}
            onSettingsChange={changeSettings}
            submit={submit}
            onNewChat={() => {}}
          />
        </footer>
      )}

      {panel === 'project' && (
        <Sheet title="Project" onClose={() => setPanel('none')}>
          {projects.loading && !projects.data && <p className="sheet-note">Loading projects…</p>}
          {projects.data?.map((each) => (
            <SheetOption
              key={each.id}
              label={each.name}
              description={each.path || each.id}
              selected={each.id === projectId}
              onClick={() => {
                setPanel('none')
                if (each.id !== projectId) navigate(`/p/${encodeURIComponent(each.id)}/new`)
              }}
            />
          ))}
        </Sheet>
      )}

      {panel === 'model' && (
        <Sheet title="Model" onClose={() => setPanel('none')}>
          {capabilities.loading && !models && <p className="sheet-note">Loading models…</p>}
          {capabilities.error && <p className="sheet-note form-error">{capabilities.error.message}</p>}
          {models?.map((option) => (
            <SheetOption
              key={option.value}
              label={option.displayName}
              description={option.description}
              selected={option === selected}
              onClick={() => {
                const keepsEffort = option.supportedEffortLevels?.includes(settings.effort) ?? false
                updateSettings({ model: modelValue(option), effort: keepsEffort ? settings.effort : '' })
                setPanel('none')
              }}
            />
          ))}
        </Sheet>
      )}

      {panel === 'prompts' && (
        <PromptsSheet
          draft={localStorage.getItem(draftKey) ?? ''}
          onInsert={(body) => {
            insertPromptIntoDraft(body)
            setPanel('none')
          }}
          onClose={() => {
            prompts.reload()
            setPanel('none')
          }}
        />
      )}
    </main>
  )
}
