import {
  Bookmark,
  ChevronDown,
  ChevronRight,
  Folder,
  Plus,
  Shield,
  SlidersHorizontal,
  Sparkles,
  X,
} from 'lucide-react'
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
  modeLabel,
  modelLabel,
  modelValue,
  offeredModes,
  saveNewChatAgent,
  saveNewChatSettings,
  selectedModel,
} from '../chat/runSettings'
import Sheet, { SheetOption } from '../chat/Sheet'
import { agentName, claudeAgentId, offers, useAgents } from '../chat/useAgent'
import AgentBadge from '../components/AgentBadge'
import IconLink from '../components/IconLink'
import NoAgent from '../components/NoAgent'
import { useAttention, useCapabilities } from '../live'
import type { Agent, OutgoingMessage, Project, RunSettings } from '../types'
import './newChat.css'

type PickerPanel = 'none' | 'project' | 'model' | 'effort' | 'mode' | 'prompts' | 'new_prompt'

function runningCountForAgent(
  attention: ReturnType<typeof useAttention>['data'],
  agentId: string,
): number {
  if (!attention) return 0
  let count = 0
  for (const [key, isRunning] of Object.entries(attention.ducorin)) {
    if (!isRunning) continue
    const status = attention.sessions[key]
    if (status === 'idle') continue
    const runAgent = attention.runs[key]?.agent || claudeAgentId
    if (runAgent === agentId) count += 1
  }
  return count
}

function agentStateLabel(agent: Agent, runningCount: number): { text: string; tone: 'ready' | 'busy' | 'off' } {
  if (agent.state === 'notInstalled') return { text: 'Not installed', tone: 'off' }
  if (agent.state === 'off') return { text: 'Turned off', tone: 'off' }
  if (agent.state === 'removed') return { text: 'Removed', tone: 'off' }
  if (runningCount > 0) return { text: `${runningCount} running`, tone: 'busy' }
  return { text: 'Ready', tone: 'ready' }
}

export default function NewChat({ projectId }: { projectId: string }) {
  const encodedProject = encodeURIComponent(projectId)
  const projectPath = `/p/${encodedProject}`
  const draftKey = `ducorin.draft.${projectId}/new`
  const projects = useApi<Project[]>('/api/projects')
  const prompts = useApi<SavedPrompt[]>('/api/prompts')
  const attention = useAttention()
  const allAgents = (useAgents().data ?? []).filter((each) => each.state !== 'removed')
  const readyAgents = allAgents.filter((each) => each.state === 'ready')
  const project = projects.data?.find((each) => each.id === projectId)
  const [picked, setPicked] = useState<string>()
  const wanted = picked ?? loadNewChatAgent(projectId)
  const agent = readyAgents.find((each) => each.id === wanted) ?? readyAgents.find((each) => each.default) ?? readyAgents[0]
  const [edited, setEdited] = useState<Record<string, RunSettings>>({})
  const settings = agent ? (edited[agent.id] ?? loadNewChatSettings(agent.id)) : defaultSettings
  const capabilities = useCapabilities(
    agent ? `/api/projects/${encodedProject}/capabilities?agent=${encodeURIComponent(agent.id)}` : null,
  )
  const [panel, setPanel] = useState<PickerPanel>('none')
  const [draftRevision, setDraftRevision] = useState(0)
  const [, navigate] = useLocation()

  const submit = async (message: OutgoingMessage) => {
    const created = await apiPost<{ sessionId: string }>(`/api/projects/${encodedProject}/sessions`, {
      ...message,
      settings: { ...settings, agent: agent?.id },
    })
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
  const availableModes = offeredModes(modeChoices, selected, settings.mode)
  const effectiveMode = settings.mode || (availableModes[0]?.id ?? 'default')

  const hasSetupRows =
    agent && (offers(agent, 'models') || offers(agent, 'effort') || offers(agent, 'modes'))

  return (
    <main className="page chat-page new-chat-page">
      <header className="chat-header new-chat-header">
        <IconLink href={projectPath} label="Close">
          <X size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1 className="new-chat-title">New chat</h1>
        <button
          type="button"
          className="icon-button"
          onClick={() => setPanel('prompts')}
          aria-label="Saved prompts"
          title="Saved prompts"
        >
          <Bookmark size={21} strokeWidth={1.8} aria-hidden="true" />
        </button>
      </header>

      <div className="new-chat-body">
        <div className="section-label new-chat-section-label">Project</div>
        <div className="ui-group">
          <button type="button" className="ui-row" onClick={() => setPanel('project')}>
            <span className="ui-row-icon" aria-hidden="true">
              <Folder size={20} strokeWidth={1.8} />
            </span>
            <div className="ui-row-main">
              <div className="ui-row-title">{project?.name ?? 'Select project'}</div>
              {project?.path && <div className="ui-row-sub">{project.path}</div>}
            </div>
            <ChevronDown size={18} strokeWidth={1.9} className="ui-row-chevron" aria-hidden="true" />
          </button>
        </div>

        <NoAgent />

        {allAgents.length > 0 && (
          <>
            <div className="section-label new-chat-section-label">Agent</div>
            <div className="new-chat-agent-grid" role="group" aria-label="Agent">
              {allAgents.map((each) => {
                const isReady = each.state === 'ready'
                const isSelected = agent?.id === each.id
                const running = runningCountForAgent(attention.data, each.id)
                const stateInfo = agentStateLabel(each, running)
                return (
                  <button
                    key={each.id}
                    type="button"
                    className={`new-chat-agent-tile${isSelected ? ' is-selected' : ''}${!isReady ? ' is-disabled' : ''}`}
                    aria-pressed={isSelected}
                    disabled={!isReady}
                    onClick={() => {
                      setPicked(each.id)
                      saveNewChatAgent(projectId, each.id)
                    }}
                  >
                    <AgentBadge agent={each.id} size={30} />
                    <span className="new-chat-agent-name truncate">{each.name}</span>
                    <span className={`new-chat-agent-state is-${stateInfo.tone}`}>{stateInfo.text}</span>
                  </button>
                )
              })}
            </div>
          </>
        )}

        {hasSetupRows && agent && (
          <>
            <div className="section-label new-chat-section-label">Setup</div>
            <div className="ui-group">
              {offers(agent, 'models') && (
                <button type="button" className="ui-row" onClick={() => setPanel('model')}>
                  <span className="ui-row-icon" aria-hidden="true">
                    <Sparkles size={19} strokeWidth={1.8} />
                  </span>
                  <div className="ui-row-main">
                    <div className="ui-row-title">Model</div>
                    <div className="ui-row-sub">{modelLabel(settings, models)}</div>
                  </div>
                  <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
                </button>
              )}

              {offers(agent, 'effort') && (
                <button type="button" className="ui-row" onClick={() => setPanel('effort')}>
                  <span className="ui-row-icon" aria-hidden="true">
                    <SlidersHorizontal size={19} strokeWidth={1.8} />
                  </span>
                  <div className="ui-row-main">
                    <div className="ui-row-title">Effort</div>
                    <div className="ui-row-sub">
                      {settings.effort ? effortLabel(settings.effort, effortChoices) : 'Default'}
                    </div>
                  </div>
                  <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
                </button>
              )}

              {offers(agent, 'modes') && (
                <button type="button" className="ui-row" onClick={() => setPanel('mode')}>
                  <span className="ui-row-icon" aria-hidden="true">
                    <Shield size={19} strokeWidth={1.8} />
                  </span>
                  <div className="ui-row-main">
                    <div className="ui-row-title">Permissions</div>
                    <div className="ui-row-sub">{modeLabel(settings.mode, modeChoices)}</div>
                  </div>
                  <ChevronRight size={18} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
                </button>
              )}
            </div>
          </>
        )}

        <div className="section-label new-chat-section-label">Start from a saved prompt</div>
        <div className="chips-row chips-row-wrap new-chat-prompt-chips">
          {prompts.data?.map((prompt) => (
            <button
              key={prompt.id}
              type="button"
              className="chip"
              onClick={() => insertPromptIntoDraft(prompt.body)}
            >
              {prompt.title}
            </button>
          ))}
          <button type="button" className="chip" onClick={() => setPanel('new_prompt')}>
            <Plus size={14} strokeWidth={2.2} aria-hidden="true" />
            <span>New</span>
          </button>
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
            showSettingsRow={false}
            placeholder={`What should ${agentName(agent)} do?`}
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

      {panel === 'effort' && (
        <Sheet title="Effort" onClose={() => setPanel('none')}>
          <SheetOption
            label="Default"
            description="Use the agent’s default reasoning effort."
            selected={settings.effort === ''}
            onClick={() => {
              updateSettings({ effort: '' })
              setPanel('none')
            }}
          />
          {efforts.map((effort) => {
            const choice = effortChoices.find((each) => each.id === effort)
            return (
              <SheetOption
                key={effort}
                label={effortLabel(effort, effortChoices)}
                description={choice?.description}
                selected={settings.effort === effort}
                onClick={() => {
                  updateSettings({ effort })
                  setPanel('none')
                }}
              />
            )
          })}
        </Sheet>
      )}

      {panel === 'mode' && (
        <Sheet title="Permissions" onClose={() => setPanel('none')}>
          {availableModes.map((mode) => (
            <SheetOption
              key={mode.id}
              label={mode.label}
              description={mode.description}
              selected={effectiveMode === mode.id}
              onClick={() => {
                updateSettings({ mode: mode.id })
                setPanel('none')
              }}
            />
          ))}
          <p className="sheet-note">Turning permission checks off is only possible on the Mac.</p>
        </Sheet>
      )}

      {(panel === 'prompts' || panel === 'new_prompt') && (
        <PromptsSheet
          draft={localStorage.getItem(draftKey) ?? ''}
          initialCreate={panel === 'new_prompt'}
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
