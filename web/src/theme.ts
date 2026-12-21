import { useEffect, useState } from 'react'
import { useApi } from './api'

// Ducorin's own Ember pair (the default), the same choices Claude Code offers in /theme, and following the
// phone's own light/dark setting.
export const themeChoices = [
  { id: 'auto', label: 'Auto (match device)' },
  { id: 'ember-dark', label: 'Ember Dark' },
  { id: 'ember-light', label: 'Ember Light' },
  { id: 'dark', label: 'Claude Dark' },
  { id: 'light', label: 'Claude Light' },
  { id: 'dark-daltonized', label: 'Dark (colorblind)' },
  { id: 'light-daltonized', label: 'Light (colorblind)' },
  { id: 'dark-ansi', label: 'Dark (ANSI)' },
  { id: 'light-ansi', label: 'Light (ANSI)' },
  { id: 'catppuccin-mocha', label: 'Catppuccin Mocha' },
  { id: 'catppuccin-macchiato', label: 'Catppuccin Macchiato' },
  { id: 'catppuccin-latte', label: 'Catppuccin Latte' },
  { id: 'tokyo-night', label: 'Tokyo Night' },
  { id: 'tokyo-night-storm', label: 'Tokyo Night Storm' },
  { id: 'tokyo-night-day', label: 'Tokyo Night Day' },
  { id: 'dracula', label: 'Dracula' },
  { id: 'nord', label: 'Nord' },
  { id: 'gruvbox-dark', label: 'Gruvbox Dark' },
  { id: 'gruvbox-light', label: 'Gruvbox Light' },
  { id: 'rose-pine', label: 'Rosé Pine' },
  { id: 'rose-pine-dawn', label: 'Rosé Pine Dawn' },
] as const

export type BuiltinTheme = (typeof themeChoices)[number]['id']
// A theme from a JSON file in the themes folder on the computer (internal/theme) is chosen as "custom:<id>".
export type ThemeChoice = BuiltinTheme | `custom:${string}`

export type CustomTheme = { id: string; name: string; base: 'dark' | 'light'; colors: Record<string, string> }
export type ThemeFile = { file: string; theme?: CustomTheme; problem?: string }
export type ThemesSummary = { folder: string; themes: ThemeFile[] }

export type ThemeState = {
  choice: ThemeChoice
  choose: (choice: ThemeChoice) => void
  files: ThemesSummary | undefined
  reloadFiles: () => void
}

const customPrefix = 'custom:'

export function customChoice(theme: CustomTheme): ThemeChoice {
  return `${customPrefix}${theme.id}`
}

// index.html reads these keys before the page draws, so the first paint already has the right colors.
const storageKey = 'ducorin.theme'
const customStorageKey = 'ducorin.theme.custom'
const darkQuery = window.matchMedia('(prefers-color-scheme: dark)')

export function resolveTheme(choice: BuiltinTheme): Exclude<BuiltinTheme, 'auto'> {
  return choice === 'auto' ? (darkQuery.matches ? 'ember-dark' : 'ember-light') : choice
}

export function customBase(theme: CustomTheme): BuiltinTheme {
  return theme.base === 'light' ? 'ember-light' : 'ember-dark'
}

function storedChoice(): ThemeChoice {
  const stored = localStorage.getItem(storageKey)
  if (stored?.startsWith(customPrefix)) return stored as ThemeChoice
  return themeChoices.some((choice) => choice.id === stored) ? (stored as BuiltinTheme) : 'auto'
}

function cachedCustomTheme(): CustomTheme | undefined {
  try {
    return JSON.parse(localStorage.getItem(customStorageKey) ?? 'null') ?? undefined
  } catch {
    return undefined
  }
}

// The files list is undefined until it loads (or when signed out); until then the copy cached on this
// device stands in, so a custom theme survives a reload and the sign-in page.
function findCustomTheme(choice: ThemeChoice, files: ThemesSummary | undefined): CustomTheme | undefined {
  if (!choice.startsWith(customPrefix)) return undefined
  const id = choice.slice(customPrefix.length)
  if (files) return files.themes.find((file) => file.theme?.id === id)?.theme
  const cached = cachedCustomTheme()
  return cached?.id === id ? cached : undefined
}

// The color names set inline are kept on <html> (index.html writes them too) so the next theme can clear them.
function setInlineColors(colors: Record<string, string>) {
  const root = document.documentElement
  for (const name of (root.dataset.themeColors ?? '').split(' ').filter(Boolean)) root.style.removeProperty(`--${name}`)
  for (const [name, value] of Object.entries(colors)) root.style.setProperty(`--${name}`, value)
  root.dataset.themeColors = Object.keys(colors).join(' ')
}

function apply(choice: ThemeChoice, files: ThemesSummary | undefined) {
  const custom = findCustomTheme(choice, files)
  if (custom) {
    localStorage.setItem(customStorageKey, JSON.stringify(custom))
    document.documentElement.dataset.theme = customBase(custom)
    setInlineColors(custom.colors)
  } else {
    document.documentElement.dataset.theme = resolveTheme(choice.startsWith(customPrefix) ? 'auto' : (choice as BuiltinTheme))
    setInlineColors({})
  }
  // Android colors its status bar and task switcher card with this.
  const background = getComputedStyle(document.documentElement).getPropertyValue('--background').trim()
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', background)
}

// The theme is a setting of each device (a phone may want light while the Mac stays dark), so the choice is
// kept in the browser; only the custom theme files live on the computer.
export function useTheme(signedIn: boolean): ThemeState {
  const [choice, setChoice] = useState(storedChoice)
  const files = useApi<ThemesSummary>(signedIn ? '/api/themes' : null)

  useEffect(() => {
    apply(choice, files.data)
    // A custom theme whose file is gone falls back to Auto, so it follows the device too.
    const followsDevice = choice === 'auto' || (choice.startsWith(customPrefix) && !findCustomTheme(choice, files.data))
    if (!followsDevice) return
    const follow = () => apply(choice, files.data)
    darkQuery.addEventListener('change', follow)
    return () => darkQuery.removeEventListener('change', follow)
  }, [choice, files.data])

  const choose = (next: ThemeChoice) => {
    localStorage.setItem(storageKey, next)
    setChoice(next)
  }
  return { choice, choose, files: files.data, reloadFiles: files.reload }
}
