import { useSyncExternalStore } from 'react'

// Chrome and Edge hand over an install prompt once; Safari has none and installs through the Share menu.
type InstallPromptEvent = Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }> }

export type InstallState = 'unavailable' | 'ready' | 'ios' | 'installed'

let promptEvent: InstallPromptEvent | null = null
let installed = false
const listeners = new Set<() => void>()

function notify() {
  listeners.forEach((listener) => listener())
}

function runsAsInstalledApp(): boolean {
  return matchMedia('(display-mode: standalone)').matches || (navigator as Navigator & { standalone?: boolean }).standalone === true
}

function isAppleTouchDevice(): boolean {
  return /iphone|ipad|ipod/i.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
}

function currentState(): InstallState {
  if (installed || runsAsInstalledApp()) return 'installed'
  if (promptEvent) return 'ready'
  if (isAppleTouchDevice()) return 'ios'
  return 'unavailable'
}

window.addEventListener('beforeinstallprompt', (event) => {
  event.preventDefault()
  promptEvent = event as InstallPromptEvent
  notify()
})

window.addEventListener('appinstalled', () => {
  installed = true
  promptEvent = null
  notify()
})

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export function useInstallState(): InstallState {
  return useSyncExternalStore(subscribe, currentState)
}

export async function installApp(): Promise<void> {
  if (!promptEvent) return
  const event = promptEvent
  promptEvent = null
  notify()
  await event.prompt()
  const { outcome } = await event.userChoice
  if (outcome === 'dismissed') {
    promptEvent = event
    notify()
  }
}
