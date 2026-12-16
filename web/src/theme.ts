import { useEffect, useState } from 'react'

// The same choices Claude Code offers in /theme, plus following the phone's own light/dark setting.
export const themeChoices = [
  { id: 'auto', label: 'Auto (match this device)' },
  { id: 'dark', label: 'Dark mode' },
  { id: 'light', label: 'Light mode' },
  { id: 'dark-daltonized', label: 'Dark mode (colorblind-friendly)' },
  { id: 'light-daltonized', label: 'Light mode (colorblind-friendly)' },
  { id: 'dark-ansi', label: 'Dark mode (ANSI colors only)' },
  { id: 'light-ansi', label: 'Light mode (ANSI colors only)' },
] as const

export type ThemeChoice = (typeof themeChoices)[number]['id']

// index.html reads this key before the page draws, so the first paint already has the right colors.
const storageKey = 'tether.theme'
const darkQuery = window.matchMedia('(prefers-color-scheme: dark)')

function storedChoice(): ThemeChoice {
  const stored = localStorage.getItem(storageKey)
  return themeChoices.some((choice) => choice.id === stored) ? (stored as ThemeChoice) : 'auto'
}

function apply(choice: ThemeChoice) {
  const theme = choice === 'auto' ? (darkQuery.matches ? 'dark' : 'light') : choice
  document.documentElement.dataset.theme = theme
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
