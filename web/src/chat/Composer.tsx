import { useLayoutEffect, useRef, useState } from 'react'
import { apiPost, errorMessage } from '../api'
import { formatAgo } from '../format'
import type { SessionStatus } from '../types'

type SendState = { kind: 'ready' } | { kind: 'sending' } | { kind: 'failed'; message: string }

type Props = {
  projectId: string
  sessionId: string
  status: SessionStatus | undefined
  // tether: Tether runs Claude for this session; elsewhereAt: recent use from VS Code or a terminal.
  tether: boolean
  elsewhereAt: string | undefined
  problem: string | undefined
  onSent: () => void
}

// On a touch keyboard Enter makes a new line and the button sends; with a real keyboard Enter sends.
const touchKeyboard = matchMedia('(pointer: coarse)').matches

function fitHeight(input: HTMLTextAreaElement | null) {
  if (!input) return
  input.style.height = 'auto'
  input.style.height = `${input.scrollHeight}px`
}

export default function Composer({ projectId, sessionId, status, tether, elsewhereAt, problem, onSent }: Props) {
  const base = `/api/projects/${encodeURIComponent(projectId)}/sessions/${encodeURIComponent(sessionId)}`
  const draftKey = `tether.draft.${projectId}/${sessionId}`
  const [text, setText] = useState(() => localStorage.getItem(draftKey) ?? '')
  const [state, setState] = useState<SendState>({ kind: 'ready' })
  const input = useRef<HTMLTextAreaElement>(null)

  useLayoutEffect(() => fitHeight(input.current), [text])

  const busy = status === 'working' || status === 'needs_you'
  const usedElsewhere = !tether && elsewhereAt !== undefined
  // A second Claude on the same chat would write into the same file at the same time.
  const blockedByElsewhere = usedElsewhere && busy
  const canStop = tether && busy
  const hasText = text.trim() !== ''

  const changeText = (value: string) => {
    setText(value)
    if (value) localStorage.setItem(draftKey, value)
    else localStorage.removeItem(draftKey)
  }

  const send = async () => {
    if (!hasText || state.kind === 'sending' || blockedByElsewhere) return
    setState({ kind: 'sending' })
    try {
      await apiPost(`${base}/messages`, { text })
      setText('')
      localStorage.removeItem(draftKey)
      setState({ kind: 'ready' })
      // Hiding the keyboard shows the reply coming in.
      if (touchKeyboard) input.current?.blur()
      onSent()
    } catch (caught) {
      setState({ kind: 'failed', message: errorMessage(caught) })
    }
  }

  const stop = async () => {
    try {
      await apiPost(`${base}/interrupt`, {})
    } catch (caught) {
      setState({ kind: 'failed', message: errorMessage(caught) })
    }
  }

  return (
    <div className="composer">
      {usedElsewhere && (
        <p className="composer-note composer-warning">
          {blockedByElsewhere
            ? 'Claude is working on this chat in VS Code or a terminal. Wait until it finishes there.'
            : `Used in VS Code or a terminal ${formatAgo(elsewhereAt!)}. Messages sent here show up there only after reopening the chat.`}
        </p>
      )}
      {problem && <p className="composer-note composer-error">{problem}</p>}
      {state.kind === 'failed' && <p className="composer-note composer-error">{state.message}</p>}
      <div className="composer-card">
        <textarea
          ref={input}
          className="composer-input"
          rows={1}
          placeholder="Message Claude"
          value={text}
          onChange={(event) => changeText(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter' && !event.shiftKey && !touchKeyboard && !event.nativeEvent.isComposing) {
              event.preventDefault()
              send()
            }
          }}
          enterKeyHint={touchKeyboard ? 'enter' : 'send'}
        />
        <div className="composer-toolbar">
          <span className={`composer-status${busy ? ' composer-status-busy' : ''}`}>
            {state.kind === 'sending' ? 'Sending…' : status === 'working' ? 'Working…' : status === 'needs_you' ? 'Waiting for you' : ''}
          </span>
          {canStop && !hasText ? (
            <button type="button" className="composer-button composer-stop" onClick={stop} aria-label="Stop" title="Stop">
              <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
                <rect x="3" y="3" width="10" height="10" rx="1.5" fill="currentColor" />
              </svg>
            </button>
          ) : (
            <button
              type="button"
              className="composer-button"
              onClick={send}
              disabled={!hasText || state.kind === 'sending' || blockedByElsewhere}
              aria-label="Send"
              title="Send"
            >
              <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
                <path d="M8 13V3M3.5 7.5 8 3l4.5 4.5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
              </svg>
            </button>
          )}
        </div>
      </div>
    </div>
  )
}
