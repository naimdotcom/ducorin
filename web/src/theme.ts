import { useEffect, useState } from 'react'

// Tether's own Ember pair (the default), the same choices Claude Code offers in /theme, and following the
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

export type ThemeChoice = (typeof themeChoices)[number]['id']

// index.html reads this key before the page draws, so the first paint already has the right colors.
const storageKey = 'tether.theme'
const darkQuery = window.matchMedia('(prefers-color-scheme: dark)')

export function resolveTheme(choice: ThemeChoice): Exclude<ThemeChoice, 'auto'> {
  return choice === 'auto' ? (darkQuery.matches ? 'ember-dark' : 'ember-light') : choice
}

function storedChoice(): ThemeChoice {
  const stored = localStorage.getItem(storageKey)
  return themeChoices.some((choice) => choice.id === stored) ? (stored as ThemeChoice) : 'auto'
}

function apply(choice: ThemeChoice) {
  document.documentElement.dataset.theme = resolveTheme(choice)
  // Android colors its status bar and task switcher card with this.
  const background = getComputedStyle(document.documentElement).getPropertyValue('--background').trim()
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', background)
}

// The theme is a setting of each device (a phone may want light while the Mac stays dark), so it is kept
// in the browser, not on the Mac.
export function useTheme(): [ThemeChoice, (choice: ThemeChoice) => void] {
  const [choice, setChoice] = useState(storedChoice)

  useEffect(() => {
    apply(choice)
    if (choice !== 'auto') return
    const follow = () => apply('auto')
    darkQuery.addEventListener('change', follow)
    return () => darkQuery.removeEventListener('change', follow)
  }, [choice])

  const choose = (next: ThemeChoice) => {
    localStorage.setItem(storageKey, next)
    setChoice(next)
  }
  return [choice, choose]
}
