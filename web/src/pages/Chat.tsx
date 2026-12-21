import {
  AlertTriangle,
  Archive,
  Bell,
  BellOff,
  ChevronLeft,
  ChevronsUp,
  Ellipsis,
  GitBranch,
  Minimize2,
  Pencil,
  Pin,
  Plus,
  Search,
  Square,
} from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useLocation } from 'wouter'
import { apiPost, apiPut, errorMessage, useApi } from '../api'
import '../chat/chat.css'
import './chatOrganize.css'
import Composer, { type ComposerNote } from '../chat/Composer'
import { defaultSettings, formatTokens } from '../chat/runSettings'
import Sheet from '../chat/Sheet'
import TaskQueue from '../chat/TaskQueue'
import Transcript from '../chat/Transcript'
import { agentName, claudeAgentId, offers, unavailableReason, useAgent, useAgentName } from '../chat/useAgent'
import IconLink from '../components/IconLink'
import PermissionCard from '../components/PermissionCard'
import { ChatSkeleton } from '../components/Skeleton'
import StatusDot from '../components/StatusDot'
import { formatAgo } from '../format'
import { useAttention, useTranscript } from '../live'
import type { GitStatus, OutgoingMessage, Project, RunSettings, SessionStatus, SessionSummary } from '../types'

// Within this many pixels of the bottom counts as "at the bottom", so new messages keep it scrolled down.
const stickToBottomSlack = 120

type MenuState =
  | { kind: 'closed' }
  | { kind: 'open' }
  | { kind: 'rename'; draft: string; saving: boolean }
  | { kind: 'failed'; message: string }

const statusLabels: Record<SessionStatus, string> = {
  needs_you: 'Needs you',
  working: 'Working',
  idle: 'Idle',
}

export default function Chat({ projectId, sessionId }: { projectId: string; sessionId: string }) {
  const encodedProject = encodeURIComponent(projectId)
  const projectPath = `/p/${encodedProject}`
  const base = `/api/projects/${encodedProject}/sessions/${encodeURIComponent(sessionId)}`
  const transcript = useTranscript(projectId, sessionId)
  const sessions = useApi<SessionSummary[]>(`/api/projects/${encodedProject}/sessions`)
  const projects = useApi<Project[]>('/api/projects')
  const gitStatus = useApi<GitStatus>(`/api/projects/${encodedProject}/git/status`)
  const session = sessions.data?.find((each) => each.id === sessionId)
  const project = projects.data?.find((each) => each.id === projectId)
  const branch = gitStatus.data?.repos?.[0]?.branch
  const changedFilesCount = gitStatus.data?.repos.reduce((sum, repo) => sum + repo.files.length, 0) ?? 0
  const atBottom = useRef(true)
  const page = useRef<HTMLElement>(null)
  const attention = useAttention()
  const [menu, setMenu] = useState<MenuState>({ kind: 'closed' })
  const [errorDetailsOpen, setErrorDetailsOpen] = useState(false)
  const [, navigate] = useLocation()
  const key = `${projectId}/${sessionId}`
  const waiting = attention.data?.permissions.filter((request) => request.project === projectId && request.session === sessionId) ?? []
  const status = attention.data?.sessions[key]
  const effectiveStatus: SessionStatus = status ?? 'idle'
  const ducorin = attention.data?.ducorin[key] ?? false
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
  const canStop = ducorin && chatAgent.kind === 'ready' && offers(chatAgent.agent, 'stop')
  const preview = busy ? run?.preview : undefined
  // A chat just started from the phone has no file until Claude writes its first line.
  const starting = ducorin && transcript.error === 'not found'
  const title = session?.title ?? transcript.items.find((item) => item.kind === 'user')?.text ?? 'New chat'
  const muted = project?.muted ?? false

  // The chat scrolls inside the app shell's content area, not the window.
  const scroller = () => (page.current ? scrollContainerOf(page.current) : null)

  const scrollToBottom = () => {
    const container = scroller()
    if (container) container.scrollTop = container.scrollHeight
  }

  useEffect(() => {
    const container = scroller()
    if (!container) return
    const onScroll = () => {
      atBottom.current = container.scrollHeight - container.scrollTop - container.clientHeight < stickToBottomSlack
    }
    container.addEventListener('scroll', onScroll, { passive: true })
    return () => container.removeEventListener('scroll', onScroll)
  }, [])

  useLayoutEffect(() => {
    if (atBottom.current) scrollToBottom()
  }, [transcript.items.length, waiting.length, preview])

  // Images and long blocks grow the page after it first renders; a chat that was at the bottom stays there.
  useEffect(() => {
    const element = page.current
    if (!element) return
    const observer = new ResizeObserver(() => {
      if (atBottom.current) scrollToBottom()
    })
    observer.observe(element)
    return () => observer.disconnect()
  }, [])

  // Each tap moves up to the next message of mine above the top of the screen.
  const jumpToPreviousPrompt = () => {
    const container = scroller()
    const header = page.current?.querySelector('.chat-header')
    if (!container || !header) return
    const headerBottom = header.getBoundingClientRect().bottom
    const prompts = Array.from(page.current?.querySelectorAll('.user-entry') ?? [])
    const target = prompts.reverse().find((prompt) => prompt.getBoundingClientRect().top < headerBottom - 4)
    if (!target) return
    atBottom.current = false
    container.scrollTo({ top: container.scrollTop + target.getBoundingClientRect().top - headerBottom - 8, behavior: 'smooth' })
  }
  const hasPrompts = transcript.items.some((item) => item.kind === 'user')

  const followNewMessages = () => {
    atBottom.current = true
    scrollToBottom()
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

  const usedElsewhere = !ducorin && elsewhereAt !== undefined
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
  const fullSubtitle = [project?.name ?? projectId, agentId && nameOf(agentId), branch, session?.source].filter(Boolean).join(' · ')
  const changesSubtitle = gitStatus.data
    ? changedFilesCount > 0
      ? `${changedFilesCount} ${changedFilesCount === 1 ? 'file' : 'files'}`
      : 'Clean working tree'
    : 'Git status and diffs'
  const compactSubtitle =
    run && run.contextWindow > 0
      ? `${formatTokens(run.contextUsed)} of ${formatTokens(run.contextWindow)} tokens used${contextHigh ? ' · Compacting frees space' : ''}`
      : 'Summarize to free up context'

  return (
    <main ref={page} className="page chat-page">
      <header className="chat-header">
        <IconLink href={projectPath} label="Back">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <div className="chat-header-title-wrap" title={fullSubtitle}>
          <h1 className="chat-title truncate">
            {session?.pinned && <Pin size={14} strokeWidth={2} className="chat-pin-icon" aria-label="Pinned" />}
            {title}
          </h1>
          <div className="chat-subtitle truncate">
            <span className={`chat-subtitle-status chat-subtitle-status-${effectiveStatus}`}>
              <StatusDot status={effectiveStatus} showIdle size="sm" decorative />
              <span>{statusLabels[effectiveStatus]}</span>
            </span>
            <span className="chat-subtitle-sep" aria-hidden="true">·</span>
            <span className="chat-subtitle-project truncate">{project?.name ?? projectId}</span>
          </div>
        </div>
        <button type="button" className="icon-button" onClick={() => setMenu({ kind: 'open' })} aria-label="Chat menu" title="Chat menu">
          <Ellipsis size={20} strokeWidth={1.85} aria-hidden="true" />
        </button>
      </header>
      {transcript.error && !starting && transcript.items.length === 0 ? (
        <section className="chat-error-state" aria-label="Chat failed to load">
          <div className="chat-error-icon" aria-hidden="true">
            <AlertTriangle size={28} strokeWidth={1.85} />
          </div>
          <h2 className="chat-error-title">Couldn&apos;t load this chat</h2>
          <p className="chat-error-text">
            The agent session couldn&apos;t be read right now. Your messages are safe.
          </p>
          <div className="chat-error-actions">
            <button
              type="button"
              className="btn btn-secondary"
              aria-expanded={errorDetailsOpen}
              onClick={() => setErrorDetailsOpen((open) => !open)}
            >
              Details
            </button>
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => {
                setErrorDetailsOpen(false)
                transcript.reload()
              }}
            >
              Try again
            </button>
          </div>
          {errorDetailsOpen && <pre className="chat-error-details">{transcript.error}</pre>}
        </section>
      ) : (
        <>
          {transcript.error && !starting && <p className="form-error">{transcript.error}</p>}
          {starting && <p className="hint">Starting {name}…</p>}
          {transcript.loading && !starting && <ChatSkeleton />}
          <Transcript key={key} items={transcript.items} />
        </>
      )}
      {preview && (
        <div className="typing-preview" aria-live="polite">
          {preview}
        </div>
      )}
      <footer className="chat-footer">
        {hasPrompts && (
          <button type="button" className="chat-previous-prompt" onClick={jumpToPreviousPrompt} aria-label="Go to my previous message" title="Go to my previous message">
            <ChevronsUp size={20} strokeWidth={1.9} aria-hidden="true" />
          </button>
        )}
        {waiting.length > 0 && (
          <section className="waiting chat-waiting">
            {waiting.map((request) => (
              <PermissionCard key={request.id} request={request} />
            ))}
          </section>
        )}
        {queue && queue.items.length > 0 && (
          <TaskQueue projectId={projectId} sessionId={sessionId} queue={queue} />
        )}
        {chatAgent.kind === 'ready' && (
          <Composer
            key={key}
            projectId={projectId}
            agent={chatAgent.agent}
            draftKey={`ducorin.draft.${key}`}
            settings={run ?? defaultSettings}
            activeModel={run?.activeModel}
            context={run && run.contextWindow > 0 ? { used: run.contextUsed, window: run.contextWindow } : undefined}
            status={status}
            notes={notes}
            blocked={blockedByElsewhere}
            onSettingsChange={changeSettings}
            submit={submit}
            stop={canStop ? stop : undefined}
            onNewChat={newChat}
          />
        )}
        {(chatAgent.kind === 'unavailable' || chatAgent.kind === 'missing') && (
          <p className="hint chat-unavailable">
            {chatAgent.kind === 'unavailable' ? unavailableReason(chatAgent.agent) : 'This chat’s agent is no longer in Ducorin.'} You can still read the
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
                <button type="button" className="btn btn-secondary" onClick={() => setMenu({ kind: 'open' })} disabled={menu.saving}>
                  Cancel
                </button>
                <button type="submit" className="btn btn-primary" disabled={menu.saving}>
                  {menu.saving ? 'Saving…' : 'Save'}
                </button>
              </div>
            </form>
          ) : (
            <div className="chat-menu-sheet">
              <div className="add-sheet-grid">
                <button type="button" className="add-sheet-tile" onClick={newChat}>
                  <span className="add-sheet-icon">
                    <Plus size={22} strokeWidth={1.85} aria-hidden="true" />
                  </span>
                  <span className="add-sheet-label">New</span>
                </button>
                <button
                  type="button"
                  className={`add-sheet-tile${session?.pinned ? ' is-selected' : ''}`}
                  onClick={() =>
                    runFromMenu(async () => {
                      await apiPut(`${base}/metadata`, { pinned: !session?.pinned })
                      sessions.reload()
                    })
                  }
                >
                  <span className="add-sheet-icon">
                    <Pin size={20} strokeWidth={1.85} aria-hidden="true" />
                  </span>
                  <span className="add-sheet-label">{session?.pinned ? 'Unpin' : 'Pin'}</span>
                </button>
                <button
                  type="button"
                  className="add-sheet-tile"
                  onClick={() => setMenu({ kind: 'rename', draft: session?.customTitle ?? session?.title ?? '', saving: false })}
                >
                  <span className="add-sheet-icon">
                    <Pencil size={20} strokeWidth={1.85} aria-hidden="true" />
                  </span>
                  <span className="add-sheet-label">Rename</span>
                </button>
                <button
                  type="button"
                  className="add-sheet-tile"
                  onClick={() => navigate(`${projectPath}/search`)}
                >
                  <span className="add-sheet-icon">
                    <Search size={20} strokeWidth={1.85} aria-hidden="true" />
                  </span>
                  <span className="add-sheet-label">Search</span>
                </button>
              </div>

              <div className="ui-group sheet-group">
                <button
                  type="button"
                  className="ui-row"
                  onClick={() => navigate(`${projectPath}/changes`)}
                >
                  <span className="ui-row-icon" aria-hidden="true">
                    <GitBranch size={20} strokeWidth={1.8} />
                  </span>
                  <div className="ui-row-main">
                    <div className="ui-row-title">View changes</div>
                    <div className="ui-row-sub">{changesSubtitle}</div>
                  </div>
                </button>
                <button
                  type="button"
                  className="ui-row"
                  onClick={() =>
                    runFromMenu(async () => {
                      await apiPut(`/api/projects/${encodedProject}/mute`, { muted: !muted })
                      projects.reload()
                    })
                  }
                >
                  <span className="ui-row-icon" aria-hidden="true">
                    {muted ? <Bell size={20} strokeWidth={1.8} /> : <BellOff size={20} strokeWidth={1.8} />}
                  </span>
                  <div className="ui-row-main">
                    <div className="ui-row-title">{muted ? `Unmute ${project?.name ?? 'project'}` : `Mute ${project?.name ?? 'project'}`}</div>
                    <div className="ui-row-sub">{muted ? 'Resume push for this project' : 'Stop push for this project'}</div>
                  </div>
                </button>
                {isClaude && (
                  <button
                    type="button"
                    className="ui-row"
                    disabled={blockedByElsewhere}
                    onClick={() => runFromMenu(() => submit({ text: '/compact', images: [] }))}
                  >
                    <span className="ui-row-icon" aria-hidden="true">
                      <Minimize2 size={20} strokeWidth={1.8} />
                    </span>
                    <div className="ui-row-main">
                      <div className="ui-row-title">Compact conversation</div>
                      <div className={`ui-row-sub${contextHigh ? ' context-high' : ''}`}>{compactSubtitle}</div>
                    </div>
                  </button>
                )}
                <button
                  type="button"
                  className="ui-row"
                  onClick={() =>
                    runFromMenu(async () => {
                      await apiPut(`${base}/metadata`, { archived: !session?.archived })
                      sessions.reload()
                    })
                  }
                >
                  <span className="ui-row-icon" aria-hidden="true">
                    <Archive size={20} strokeWidth={1.8} />
                  </span>
                  <div className="ui-row-main">
                    <div className="ui-row-title">{session?.archived ? 'Unarchive chat' : 'Archive chat'}</div>
                  </div>
                </button>
              </div>

              {canStop && busy && (
                <div className="ui-group sheet-group chat-menu-stop-group">
                  <button
                    type="button"
                    className="ui-row ui-row-flush chat-menu-stop-row"
                    onClick={() => runFromMenu(stop)}
                  >
                    <span className="ui-row-icon chat-menu-stop-icon" aria-hidden="true">
                      <Square size={18} strokeWidth={2} />
                    </span>
                    <div className="ui-row-main">
                      <div className="ui-row-title chat-menu-stop-title">Stop agent</div>
                    </div>
                  </button>
                </div>
              )}
            </div>
          )}
        </Sheet>
      )}
    </main>
  )
}

function scrollContainerOf(element: HTMLElement): HTMLElement {
  for (let parent = element.parentElement; parent; parent = parent.parentElement) {
    if (/(auto|scroll)/.test(getComputedStyle(parent).overflowY)) return parent
  }
  return document.scrollingElement as HTMLElement
}
