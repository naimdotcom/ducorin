import type { ModelOption, RunSettings } from '../types'

export type ModeOption = { value: string; label: string; description: string }

// The modes the phone offers; Tether never offers turning permission checks off (internal/runner/settings.go).
export const modeOptions: ModeOption[] = [
  { value: 'default', label: 'Ask before edits', description: 'Claude asks before each file edit and command.' },
  { value: 'acceptEdits', label: 'Edit automatically', description: 'Claude edits files without asking; commands still ask.' },
  { value: 'plan', label: 'Plan mode', description: 'Claude explores and proposes a plan without changing anything.' },
  { value: 'auto', label: 'Auto mode', description: 'Claude decides which actions are safe to run without asking.' },
]

export function modeLabel(mode: string): string {
  if (mode === '') return 'Default mode'
  if (mode === 'bypassPermissions') return 'Bypass permissions'
  if (mode === 'dontAsk') return "Don't ask"
  return modeOptions.find((option) => option.value === mode)?.label ?? mode
}

export const effortLabels: Record<string, string> = { low: 'Low', medium: 'Medium', high: 'High', xhigh: 'Extra high', max: 'Max' }

// The model list names Claude Code's default "default"; Tether stores it as '' so no --model is passed.
export function modelValue(option: ModelOption): string {
  return option.value === 'default' ? '' : option.value
}

export function selectedModel(models: ModelOption[] | undefined, model: string): ModelOption | undefined {
  return models?.find((option) => modelValue(option) === model)
}

export function modelLabel(settings: RunSettings, models: ModelOption[] | undefined, activeModel?: string): string {
  const option = selectedModel(models, settings.model)
  if (option) return option.value === 'default' ? 'Default model' : option.displayName
  if (settings.model) return settings.model.charAt(0).toUpperCase() + settings.model.slice(1)
  return activeModel ? shortModelName(activeModel) : 'Default model'
}

// "claude-opus-4-8" → "Opus 4.8"
export function shortModelName(id: string): string {
  const match = /^claude-([a-z]+)-(\d+)-(\d+)/.exec(id)
  if (!match) return id
  return `${match[1].charAt(0).toUpperCase()}${match[1].slice(1)} ${match[2]}.${match[3]}`
}

export const defaultSettings: RunSettings = { model: '', mode: '', effort: '' }

const newChatSettingsKey = 'tether.newChatSettings'

export function loadNewChatSettings(): RunSettings {
  try {
    return { ...defaultSettings, ...(JSON.parse(localStorage.getItem(newChatSettingsKey) ?? '{}') as Partial<RunSettings>) }
  } catch {
    return defaultSettings
  }
}

export function saveNewChatSettings(settings: RunSettings) {
  localStorage.setItem(newChatSettingsKey, JSON.stringify(settings))
}

export function formatTokens(tokens: number): string {
  return tokens >= 1000 ? `${Math.round(tokens / 1000)}k` : String(tokens)
}
