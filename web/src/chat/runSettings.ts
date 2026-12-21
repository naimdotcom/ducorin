import type { Choice, ModelOption, RunSettings } from '../types'

// The model reports whether it can run in the "auto" mode; the other modes are always offered.
export function offeredModes(modes: Choice[], model: ModelOption | undefined, currentMode: string): Choice[] {
  return modes.filter((mode) => mode.id !== 'auto' || (model?.supportsAutoMode ?? false) || currentMode === 'auto')
}

// Modes set outside Ducorin, which no add-on file offers.
const outsideModeLabels: Record<string, string> = { bypassPermissions: 'Bypass permissions', dontAsk: "Don't ask" }

export function modeLabel(mode: string, modes: Choice[]): string {
  if (mode === '') return modes[0]?.label ?? 'Ask first'
  return modes.find((choice) => choice.id === mode)?.label ?? outsideModeLabels[mode] ?? mode
}

export function effortLabel(effort: string, efforts: Choice[]): string {
  return efforts.find((choice) => choice.id === effort)?.label ?? effort
}

// The model list names Claude Code's default "default"; Ducorin stores it as '' so no --model is passed.
export function modelValue(option: ModelOption): string {
  return option.value === 'default' ? '' : option.value
}

function modelFamily(model: string): string {
  const base = model.replace(/\[[^\]]*\]$/, '')
  const match = /^claude-([a-z]+)-/.exec(base)
  if (match) return match[1]
  return /^[a-z]+$/.test(base) ? base : ''
}

export function selectedModel(models: ModelOption[] | undefined, model: string): ModelOption | undefined {
  if (!models) return undefined
  const exact = models.find((option) => modelValue(option) === model)
  if (exact || !model) return exact
  const family = modelFamily(model)
  if (!family) return undefined
  return models.find((option) => modelValue(option) === family)
}

export function modelLabel(settings: RunSettings, models: ModelOption[] | undefined, activeModel?: string): string {
  // A full id names its exact version; the picker's family entry may be a newer one.
  if (settings.model.startsWith('claude-')) return shortModelName(settings.model)
  const option = selectedModel(models, settings.model)
  if (option) return option.value === 'default' ? 'Default model' : option.displayName
  if (settings.model) {
    const family = modelFamily(settings.model)
    if (family && activeModel && modelFamily(activeModel) === family && /^claude-/.test(activeModel)) {
      return shortModelName(activeModel)
    }
    const short = shortModelName(settings.model)
    return short.charAt(0).toUpperCase() + short.slice(1)
  }
  return activeModel ? shortModelName(activeModel) : 'Default model'
}

// "claude-opus-4-8" → "Opus 4.8", "claude-opus-4-8[1m]" → "Opus 4.8 (1M)"
export function shortModelName(id: string): string {
  const suffix = /\[1m\]$/i.test(id) ? ' (1M)' : ''
  const match = /^claude-([a-z]+)-(\d+)-(\d+)/.exec(id)
  if (!match) return id.replace(/\[1m\]$/i, ' (1M)')
  return `${match[1].charAt(0).toUpperCase()}${match[1].slice(1)} ${match[2]}.${match[3]}${suffix}`
}

export const defaultSettings: RunSettings = { model: '', mode: '', effort: '' }

const newChatSettingsKey = 'ducorin.newChatSettings'
const newChatAgentKey = 'ducorin.newChatAgent'

// The agent last used in this project, else the last one used anywhere.
export function loadNewChatAgent(projectId: string): string | undefined {
  return localStorage.getItem(`${newChatAgentKey}.${projectId}`) ?? localStorage.getItem(newChatAgentKey) ?? undefined
}

export function saveNewChatAgent(projectId: string, agentId: string) {
  localStorage.setItem(`${newChatAgentKey}.${projectId}`, agentId)
  localStorage.setItem(newChatAgentKey, agentId)
}

// Each agent remembers its own, since one agent's models mean nothing to another.
export function loadNewChatSettings(agentId: string): RunSettings {
  try {
    return { ...defaultSettings, ...(JSON.parse(localStorage.getItem(`${newChatSettingsKey}.${agentId}`) ?? '{}') as Partial<RunSettings>) }
  } catch {
    return defaultSettings
  }
}

export function saveNewChatSettings(agentId: string, settings: RunSettings) {
  localStorage.setItem(`${newChatSettingsKey}.${agentId}`, JSON.stringify(settings))
}

export function formatTokens(tokens: number): string {
  return tokens >= 1000 ? `${Math.round(tokens / 1000)}k` : String(tokens)
}
