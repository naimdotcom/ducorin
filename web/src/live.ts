import { useEffect, useRef, useState } from 'react'
import { apiGet, errorMessage, useApi } from './api'
import type { Attention, Capabilities, SessionChange, TranscriptItem, TranscriptPage } from './types'

// resync means events may have been missed (the stream was closed or dropped): re-read everything shown.
type LiveEvent = { kind: 'change'; change: SessionChange } | { kind: 'attention' } | { kind: 'capabilities' } | { kind: 'resync' }
type Listener = (event: LiveEvent) => void

// Server sends a ping event every 25s; if nothing arrives for 40s, assume the stream died silently.
const heartbeatTimeoutMs = 40_000
const livenessCheckMs = 10_000

// One EventSource for the whole app, open while anything listens and the page is visible.
const listeners = new Set<Listener>()
let source: EventSource | null = null
let lastActivityAt = 0
let livenessTimer: number | null = null
// The build this page runs, named by the first hello; a different one later means Ducorin was updated.
let loadedBuild: string | null = null
let reloadWaiting = false

function emit(event: LiveEvent) {
  listeners.forEach((listener) => listener(event))
}

function noteActivity() {
  lastActivityAt = Date.now()
}

function checkLiveness() {
  if (document.visibilityState !== 'visible' || listeners.size === 0) return
  if (!source || source.readyState === EventSource.CLOSED || Date.now() - lastActivityAt > heartbeatTimeoutMs) {
    connect()
  }
}

function connect() {
  source?.close()
  noteActivity()
  source = new EventSource('/api/events')
  // Every (re)connection may have missed events, the first one included (it races the first fetch).
  source.onopen = () => {
    noteActivity()
    emit({ kind: 'resync' })
  }
  source.onmessage = (event) => {
    noteActivity()
    emit({ kind: 'change', change: JSON.parse(event.data) as SessionChange })
  }
  source.addEventListener('attention', () => {
    noteActivity()
    emit({ kind: 'attention' })
  })
  source.addEventListener('capabilities', () => {
    noteActivity()
    emit({ kind: 'capabilities' })
  })
  source.addEventListener('ping', noteActivity)
  source.addEventListener('hello', (event) => {
    noteActivity()
    const build = (JSON.parse(event.data) as { build?: string }).build ?? ''
    if (!build) return
    if (loadedBuild === null) loadedBuild = build
    else if (build !== loadedBuild) reloadWhenNotTyping()
  })
  if (livenessTimer === null) {
    livenessTimer = window.setInterval(checkLiveness, livenessCheckMs)
  }
}

function isTyping() {
  const focused = document.activeElement
  return focused instanceof HTMLTextAreaElement || (focused instanceof HTMLInputElement && focused.type !== 'checkbox' && focused.type !== 'radio') || (focused instanceof HTMLElement && focused.isContentEditable)
}

// A new version must not wipe what is being typed, so the reload waits until the field loses focus.
function reloadWhenNotTyping() {
  if (!isTyping()) {
    window.location.reload()
    return
  }
  if (reloadWaiting) return
  reloadWaiting = true
  document.addEventListener('focusout', function reloadAfterTyping() {
    if (isTyping()) return
    document.removeEventListener('focusout', reloadAfterTyping)
    window.location.reload()
  })
}

function disconnect() {
  if (livenessTimer !== null) {
    window.clearInterval(livenessTimer)
    livenessTimer = null
  }
  source?.close()
  source = null
}

// A locked phone freezes the page and its connection can die without an error. So the stream closes when
// the page is hidden and opens fresh when it is shown again, and that reconnection catches everything up.
function followPageVisibility() {
  if (document.visibilityState === 'visible' && listeners.size > 0) connect()
  else disconnect()
}
document.addEventListener('visibilitychange', followPageVisibility)
window.addEventListener('online', followPageVisibility)
window.addEventListener('pageshow', (event) => {
  if (event.persisted) followPageVisibility()
})

function subscribe(listener: Listener): () => void {
  listeners.add(listener)
  if ((!source || source.readyState === EventSource.CLOSED) && document.visibilityState === 'visible') connect()
  return () => {
    listeners.delete(listener)
    if (listeners.size === 0) disconnect()
  }
}

function useLiveEvents(onEvent: Listener) {
  const onEventRef = useRef(onEvent)
  useEffect(() => {
    onEventRef.current = onEvent
  })
  useEffect(() => subscribe((event) => onEventRef.current(event)), [])
}

// useLiveChanges calls onChange when a session file matching the filter changes, and after reconnecting.
export function useLiveChanges(onChange: () => void, filter?: (change: SessionChange) => boolean) {
  useLiveEvents((event) => {
    if (event.kind === 'resync' || (event.kind === 'change' && (!filter || filter(event.change)))) onChange()
  })
}

// useAttention is the list of permission requests waiting for an answer and what each session is doing.
export function useAttention() {
  const attention = useApi<Attention>('/api/attention')
  useLiveEvents((event) => {
    if (event.kind === 'attention' || event.kind === 'resync') attention.reload()
  })
  return attention
}

// useCapabilities is an agent's commands, models and modes in a project; it reloads when the computer saved a newer list.
export function useCapabilities(path: string | null) {
  const capabilities = useApi<Capabilities>(path)
  useLiveEvents((event) => {
    if (event.kind === 'capabilities') capabilities.reload()
  })
  return capabilities
}

type TranscriptState = { key: string; items: TranscriptItem[]; complete: boolean; error?: string }

// useTranscript loads a session and then only the new part each time its file changes.
export function useTranscript(project: string, session: string) {
  const key = `${project}/${session}`
  const [state, setState] = useState<TranscriptState>()
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    let items: TranscriptItem[] = []
    let offset = 0
    let running = false
    let pending = false

    const pull = async () => {
      // A change that arrives during a fetch is not lost: it makes the loop run once more.
      if (running) {
        pending = true
        return
      }
      running = true
      try {
        do {
          pending = false
          const page = await apiGet<TranscriptPage>(
            `/api/projects/${encodeURIComponent(project)}/sessions/${encodeURIComponent(session)}/transcript?from=${offset}`,
            controller.signal,
          )
          if (controller.signal.aborted) return
          // The server restarts from 0 when the file got shorter than our offset (rewritten); so do we.
          if (page.size < offset) items = []
          items = items.concat(page.items)
          offset = page.next
          const complete = page.next >= page.size
          setState({ key, items, complete })
          if (!complete) pending = true
        } while (pending && !controller.signal.aborted)
      } catch (caught) {
        if (!controller.signal.aborted) setState({ key, items, complete: true, error: errorMessage(caught) })
      } finally {
        running = false
      }
    }

    pull()
    const unsubscribe = subscribe((event) => {
      if (event.kind === 'resync' || (event.kind === 'change' && event.change.project === project && event.change.session === session)) pull()
    })
    return () => {
      controller.abort()
      unsubscribe()
    }
  }, [key, project, session, attempt])

  const current = state?.key === key ? state : undefined
  return {
    items: current?.items ?? [],
    loading: !current,
    complete: current?.complete ?? false,
    error: current?.error,
    reload: () => {
      setState(undefined)
      setAttempt((value) => value + 1)
    },
  }
}
