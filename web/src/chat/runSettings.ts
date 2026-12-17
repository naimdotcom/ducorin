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
