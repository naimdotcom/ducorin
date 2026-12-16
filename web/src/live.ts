import { useEffect, useRef, useState } from 'react'
import { apiGet, errorMessage } from './api'
import type { SessionChange, TranscriptItem, TranscriptPage } from './types'

type Listener = (change: SessionChange) => void

// One EventSource for the whole app, opened while anything listens. The browser reconnects it by itself.
const listeners = new Set<Listener>()
let source: EventSource | null = null

function subscribe(listener: Listener): () => void {
  listeners.add(listener)
  if (!source) {
    source = new EventSource('/api/events')
    source.onmessage = (event) => {
      const change = JSON.parse(event.data) as SessionChange
      listeners.forEach((each) => each(change))
    }
  }
  return () => {
    listeners.delete(listener)
    if (listeners.size === 0 && source) {
      source.close()
      source = null
    }
  }
}

// useLiveChanges calls onChange for every session file change that matches the filter.
export function useLiveChanges(onChange: Listener, filter?: (change: SessionChange) => boolean) {
  const onChangeRef = useRef(onChange)
  const filterRef = useRef(filter)
  useEffect(() => {
    onChangeRef.current = onChange
    filterRef.current = filter
  })
  useEffect(
    () =>
      subscribe((change) => {
        if (!filterRef.current || filterRef.current(change)) onChangeRef.current(change)
      }),
    [],
  )
}

type TranscriptState = { key: string; items: TranscriptItem[]; complete: boolean; error?: string }

// useTranscript loads a session and then only the new part each time its file changes.
export function useTranscript(project: string, session: string) {
  const key = `${project}/${session}`
  const [state, setState] = useState<TranscriptState>()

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
    const unsubscribe = subscribe((change) => {
      if (change.project === project && change.session === session) pull()
    })
    return () => {
      controller.abort()
      unsubscribe()
    }
  }, [key, project, session])

  const current = state?.key === key ? state : undefined
  return {
    items: current?.items ?? [],
    loading: !current,
    complete: current?.complete ?? false,
    error: current?.error,
  }
}
