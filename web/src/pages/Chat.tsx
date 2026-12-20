import { ChevronLeft, Ellipsis, Pin, Square } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useLocation } from 'wouter'
import { apiPost, apiPut, errorMessage, useApi } from '../api'
import '../chat/chat.css'
import './chatOrganize.css'
import Composer, { type ComposerNote } from '../chat/Composer'
import { defaultSettings, formatTokens } from '../chat/runSettings'
import Sheet, { SheetOption } from '../chat/Sheet'
import TaskQueue from '../chat/TaskQueue'
import Transcript from '../chat/Transcript'
import { agentName, claudeAgentId, offers, unavailableReason, useAgent, useAgentName } from '../chat/useAgent'
import IconLink from '../components/IconLink'
import PermissionCard from '../components/PermissionCard'
import { ChatSkeleton } from '../components/Skeleton'
import { formatAgo } from '../format'
import { useAttention, useTranscript } from '../live'
import type { GitStatus, OutgoingMessage, Project, RunSettings, SessionSummary } from '../types'

// Within this many pixels of the bottom counts as "at the bottom", so new messages keep it scrolled down.
const stickToBottomSlack = 120

type MenuState =
  | { kind: 'closed' }
  | { kind: 'open' }
  | { kind: 'rename'; draft: string; saving: boolean }
  | { kind: 'failed'; message: string }

export default function Chat({ projectId, sessionId }: { projectId: string; sessionId: string }) {
  const projectPath = `/p/${encodeURIComponent(projectId)}`
  const base = `/api/projects/${encodeURIComponent(projectId)}/sessions/${encodeURIComponent(sessionId)}`
  const transcript = useTranscript(projectId, sessionId)
  const sessions = useApi<SessionSummary[]>(`/api/projects/${encodeURIComponent(projectId)}/sessions`)
  const projects = useApi<Project[]>('/api/projects')
  const gitStatus = useApi<GitStatus>(`/api/projects/${encodeURIComponent(projectId)}/git/status`)
  const session = sessions.data?.find((each) => each.id === sessionId)
  const project = projects.data?.find((each) => each.id === projectId)
  const branch = gitStatus.data?.repos?.[0]?.branch
  const atBottom = useRef(true)
  const attention = useAttention()
  const [menu, setMenu] = useState<MenuState>({ kind: 'closed' })
  const [queueExpanded, setQueueExpanded] = useState(false)
  const [, navigate] = useLocation()
  const key = `${projectId}/${sessionId}`
  const waiting = attention.data?.permissions.filter((request) => request.project === projectId && request.session === sessionId) ?? []
  const status = attention.data?.sessions[key]
  const tether = attention.data?.tether[key] ?? false
  const elsewhereAt = attention.data?.elsewhere[key]
  const problem = attention.data?.problems[key]
  const run = attention.data?.runs[key]
  // A running chat says who it is; otherwise the list does, and a chat in neither is Claude Code's.
  const agentId = run ? run.agent || claudeAgentId : (session?.agent ?? (sessions.data ? claudeAgentId : undefined))
  const chatAgent = useAgent(agentId)
  const agent = chatAgent.kind === 'ready' || chatAgent.kind === 'unavailable' ? chatAgent.agent : undefined
  const name = agentName(agent)
  const nameOf = useAgentName()
  const isClaude = agentId === claudeAgentId
  const queue = attention.data?.queues?.[key]
  const busy = status === 'working' || status === 'needs_you'
  const canStop = tether && chatAgent.kind === 'ready' && offers(chatAgent.agent, 'stop')
  const preview = busy ? run?.preview : undefined
  // A chat just started from the phone has no file until Claude writes its first line.
  const starting = tether && transcript.error === 'not found'
  const title = session?.title ?? transcript.items.find((item) => item.kind === 'user')?.text ?? 'New chat'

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
  }, [transcript.items.length, waiting.length, preview])

  const followNewMessages = () => {
    atBottom.current = true
    window.scrollTo(0, document.documentElement.scrollHeight)
  }

  const submit = async (message: OutgoingMessage) => {
    await apiPost(`${base}/messages`, message)
    followNewMessages()
  }

  const stop = () => apiPost(`${base}/interrupt`, {})

  const changeSettings = (settings: RunSettings) => apiPut(`${base}/settings`, settings)

  const newChat = () => navigate(`${projectPath}/new`)

  const runFromMenu = async (action: () => Promise<unknown>) => {
    try {
      await action()
      setMenu({ kind: 'closed' })
    } catch (caught) {
      setMenu({ kind: 'failed', message: errorMessage(caught) })
    }
  }

  const usedElsewhere = !tether && elsewhereAt !== undefined
  // A second Claude on the same chat would write into the same file at the same time.
  const blockedByElsewhere = usedElsewhere && busy
  const notes: ComposerNote[] = []
  if (usedElsewhere) {
    notes.push({
      kind: 'warning',
      text: blockedByElsewhere
        ? 'Claude is working on this chat in VS Code or a terminal. Wait until it finishes there.'
        : `Used in VS Code or a terminal ${formatAgo(elsewhereAt!)}. Messages sent here show up there only after reopening the chat.`,
    })
  }
  if (problem) notes.push({ kind: 'error', text: problem })
  const othersWorking = Object.entries(attention.data?.sessions ?? {})
    .filter(([other, state]) => other !== key && other.startsWith(`${projectId}/`) && state !== 'idle')
    .map(([other]) => attention.data?.runs[other]?.agent || claudeAgentId)
    .filter((other) => agentId !== undefined && other !== agentId)
  if (othersWorking.length > 0) {
    const names = [...new Set(othersWorking)].map(nameOf).join(' and ')
    notes.push({ kind: 'warning', text: `${names} is also working in this folder. Both can change the same files.` })
  }
  const contextHigh = run !== undefined && run.contextWindow > 0 && run.contextUsed / run.contextWindow >= 0.8
  const subtitle = [project?.name ?? projectId, agentId && nameOf(agentId), branch, session?.source].filter(Boolean).join(' · ')

  return (
    <main className="page chat-page">
      <header className="chat-header">
        <IconLink href={projectPath} label="Back">
          <ChevronLeft size={22} strokeWidth={1.8} aria-hidden="true" />
        </IconLink>
        <div className="chat-header-title-wrap">
          <h1 className="chat-title truncate">
            {session?.pinned && <Pin size={14} strokeWidth={2} className="chat-pin-icon" aria-label="Pinned" />}
            {title}
          </h1>
          <div className="chat-subtitle truncate">{subtitle}</div>
        </div>
        {canStop && busy && (
          <button type="button" className="chat-stop-button" onClick={stop} aria-label="Stop chat">
            <Square size={14} strokeWidth={1.8} aria-hidden="true" />
            Stop
          </button>
        )}
        <button type="button" className="icon-button" onClick={() => setMenu({ kind: 'open' })} aria-label="Chat menu" title="Chat menu">
          <Ellipsis size={20} strokeWidth={1.8} aria-hidden="true" />
        </button>
      </header>
      {transcript.error && !starting && <p className="form-error">{transcript.error}</p>}
      {starting && <p className="hint">Starting {name}…</p>}
      {transcript.loading && !starting && <ChatSkeleton />}
      <Transcript key={key} items={transcript.items} />
      {preview && (
        <div className="typing-preview" aria-live="polite">
          {preview}
        </div>
      )}
      <footer className="chat-footer">
        {waiting.length > 0 && (
          <section className="waiting chat-waiting">
            {waiting.map((request) => (
              <PermissionCard key={request.id} request={request} />
            ))}
          </section>
        )}
        {queue && queue.items.length > 0 && (queueExpanded || queue.paused) && (
          <TaskQueue projectId={projectId} sessionId={sessionId} queue={queue} />
        )}
        {chatAgent.kind === 'ready' && (
          <Composer
            key={key}
            projectId={projectId}
            agent={chatAgent.agent}
            draftKey={`tether.draft.${key}`}
            settings={run ?? defaultSettings}
            activeModel={run?.activeModel}
            context={run && run.contextWindow > 0 ? { used: run.contextUsed, window: run.contextWindow } : undefined}
            status={status}
            notes={notes}
            blocked={blockedByElsewhere}
            queueCount={queue?.items.length ?? 0}
            onQueueClick={() => setQueueExpanded((open) => !open)}
            // Compacting is Claude Code's own command; other agents list theirs under "/".
            onCompact={isClaude ? () => void submit({ text: '/compact', images: [] }) : undefined}
            onSettingsChange={changeSettings}
            submit={submit}
            stop={canStop ? stop : undefined}
            onNewChat={newChat}
          />
        )}
        {(chatAgent.kind === 'unavailable' || chatAgent.kind === 'missing') && (
          <p className="hint chat-unavailable">
            {chatAgent.kind === 'unavailable' ? unavailableReason(chatAgent.agent) : 'This chat’s agent is no longer in Tether.'} You can still read the
            chat.
          </p>
        )}
      </footer>

      {menu.kind !== 'closed' && (
        <Sheet title={menu.kind === 'rename' ? 'Rename chat' : 'Chat'} onClose={() => setMenu({ kind: 'closed' })}>
          {menu.kind === 'failed' && <p className="sheet-note form-error">{menu.message}</p>}
          {menu.kind === 'rename' ? (
            <form
              className="rename-form"
              onSubmit={(event) => {
                event.preventDefault()
                if (menu.saving) return
                setMenu({ ...menu, saving: true })
                apiPut(`${base}/metadata`, { title: menu.draft })
                  .then(() => {
                    sessions.reload()
                    setMenu({ kind: 'closed' })
                  })
                  .catch((caught: unknown) => {
                    setMenu({ kind: 'failed', message: errorMessage(caught) })
                  })
              }}
            >
              <input
                type="text"
                className="rename-input"
                value={menu.draft}
                onChange={(event) => setMenu({ ...menu, draft: event.target.value })}
                placeholder="Custom title (leave blank to reset)"
                aria-label="Chat title"
                autoFocus
              />
              <div className="rename-actions">
                <button type="button" className="secondary-button" onClick={() => setMenu({ kind: 'open' })} disabled={menu.saving}>
                  Cancel
                </button>
                <button type="submit" className="primary-button" disabled={menu.saving}>
                  {menu.saving ? 'Saving…' : 'Save'}
                </button>
              </div>
            </form>
          ) : (
            <>
              {run && run.contextWindow > 0 && (
                <p className={`sheet-note${contextHigh ? ' context-high' : ''}`}>
                  Context: {formatTokens(run.contextUsed)} of {formatTokens(run.contextWindow)} tokens used
                  {contextHigh && '. Compacting frees space.'}
                </p>
              )}
              <SheetOption label="New chat" description="Start a fresh conversation in this project." onClick={newChat} />
              <SheetOption
                label={session?.pinned ? 'Unpin chat' : 'Pin chat'}
                description={session?.pinned ? 'Stop keeping this chat at the top.' : 'Keep this chat at the top of the session list.'}
                onClick={() =>
                  runFromMenu(async () => {
                    await apiPut(`${base}/metadata`, { pinned: !session?.pinned })
                    sessions.reload()
                  })
                }
              />
              <SheetOption
                label="Rename chat"
                description="Set a custom title in Tether."
                onClick={() => setMenu({ kind: 'rename', draft: session?.customTitle ?? session?.title ?? '', saving: false })}
              />
              <SheetOption
                label={session?.archived ? 'Unarchive chat' : 'Archive chat'}
                description={session?.archived ? 'Show this chat in the session list again.' : 'Hide this chat from the main session list.'}
                onClick={() =>
                  runFromMenu(async () => {
                    await apiPut(`${base}/metadata`, { archived: !session?.archived })
                    sessions.reload()
                  })
                }
              />
              <SheetOption
                label="Search this project"
                description="Find chats and messages in this project."
                onClick={() => navigate(`${projectPath}/search`)}
              />
              <SheetOption
                label="Changes"
                description="View git status, diffs and commit changes."
                onClick={() => navigate(`${projectPath}/changes`)}
              />
              {isClaude && (
                <SheetOption
                  label="Compact conversation"
                  description="Summarize the chat so far to free up context."
                  disabled={blockedByElsewhere}
                  onClick={() => runFromMenu(() => submit({ text: '/compact', images: [] }))}
                />
              )}
              {canStop && busy && <SheetOption label={`Stop ${name}`} description="Stop the current turn, like Esc." onClick={() => runFromMenu(stop)} />}
            </>
          )}
        </Sheet>
      )}
    </main>
  )
}
