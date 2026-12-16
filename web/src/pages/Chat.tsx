import { useEffect, useLayoutEffect, useRef } from 'react'
import { Link } from 'wouter'
import { useApi } from '../api'
import '../chat/chat.css'
import Transcript from '../chat/Transcript'
import PermissionCard from '../components/PermissionCard'
import StatusDot from '../components/StatusDot'
import { useAttention, useTranscript } from '../live'
import type { SessionSummary } from '../types'

// Within this many pixels of the bottom counts as "at the bottom", so new messages keep it scrolled down.
const stickToBottomSlack = 120

export default function Chat({ projectId, sessionId }: { projectId: string; sessionId: string }) {
  const transcript = useTranscript(projectId, sessionId)
  const sessions = useApi<SessionSummary[]>(`/api/projects/${encodeURIComponent(projectId)}/sessions`)
  const session = sessions.data?.find((each) => each.id === sessionId)
  const atBottom = useRef(true)
  const attention = useAttention()
  const waiting = attention.data?.permissions.filter((request) => request.project === projectId && request.session === sessionId) ?? []

  useEffect(() => {
    const onScroll = () => {
      const distance = document.documentElement.scrollHeight - window.scrollY - window.innerHeight
      atBottom.current = distance < stickToBottomSlack
    }
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  useLayoutEffect(() => {
    if (atBottom.current) window.scrollTo(0, document.documentElement.scrollHeight)
  }, [transcript.items.length, waiting.length])

  return (
    <main className="page chat-page">
      <header className="chat-header">
        <Link className="link-button back-link" href={`/p/${encodeURIComponent(projectId)}`}>
          ← Sessions
        </Link>
        <StatusDot status={attention.data?.sessions[`${projectId}/${sessionId}`]} />
        <div className="chat-title truncate">{session?.title ?? 'Session'}</div>
        {session && <span className="source-badge">{session.source}</span>}
      </header>
      {transcript.error && <p className="form-error">{transcript.error}</p>}
      {transcript.loading && <p className="hint">Loading…</p>}
      <Transcript key={`${projectId}/${sessionId}`} items={transcript.items} />
      {waiting.length > 0 && (
        <section className="waiting chat-waiting">
          {waiting.map((request) => (
            <PermissionCard key={request.id} request={request} />
          ))}
        </section>
      )}
    </main>
  )
}
