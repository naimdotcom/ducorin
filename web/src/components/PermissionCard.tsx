import { Check, ClipboardList, FileDiff, FilePlus, Globe, ShieldAlert, Terminal } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { Link } from 'wouter'
import { ApiError, apiPost, errorMessage } from '../api'
import '../chat/chat.css'
import Diff from '../chat/Diff'
import { claudeAgentId, useAgentName } from '../chat/useAgent'
import { formatAgo } from '../format'
import { useAttention } from '../live'
import type { Hunk, PermissionReply, PermissionRequest } from '../types'
import PlanView from './PlanView'
import QuestionFlow from './QuestionFlow'
import { questionsOf } from './questionHelpers'
import AgentBadge from './AgentBadge'
import './permissionCard.css'

// Long inputs are cut for the phone screen; the full call is in the transcript.
const maxDetailLength = 2000

type Detail = { summary: string; body?: string; plan?: string; hunks?: Hunk[] }

function text(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

function cut(value: string): string {
  return value.length > maxDetailLength ? value.slice(0, maxDetailLength) + '\n…' : value
}

function editHunk(oldValue: unknown, newValue: unknown): Hunk {
  const oldStr = cut(text(oldValue))
  const newStr = cut(text(newValue))
  const oldLines = oldStr === '' ? [] : oldStr.split('\n')
  const newLines = newStr === '' ? [] : newStr.split('\n')
  return {
    oldStart: 1,
    oldLines: oldLines.length,
    newStart: 1,
    newLines: newLines.length,
    lines: [...oldLines.map((line) => `-${line}`), ...newLines.map((line) => `+${line}`)],
  }
}

function writeHunk(content: unknown): Hunk {
  const value = cut(text(content))
  const lines = value === '' ? [] : value.split('\n').map((line) => `+${line}`)
  return { oldStart: 0, oldLines: 0, newStart: 1, newLines: lines.length, lines }
}

// describe shows what the tool will actually do, so the answer is an informed one.
function describe(request: PermissionRequest): Detail {
  const input = request.toolInput ?? {}
  switch (request.toolName) {
    case 'Bash':
      return { summary: text(input.description) || 'Run a command', body: cut(text(input.command)) }
    case 'Edit':
      return {
        summary: `Edit ${text(input.file_path)}`,
        hunks: [editHunk(input.old_string, input.new_string)],
      }
    case 'MultiEdit': {
      const edits = Array.isArray(input.edits) ? input.edits : []
      const hunks = edits
        .filter((edit): edit is Record<string, unknown> => typeof edit === 'object' && edit !== null)
        .map((edit) => editHunk(edit.old_string, edit.new_string))
        .filter((hunk) => hunk.lines.length > 0)
      return {
        summary: `MultiEdit ${text(input.file_path)}`,
        hunks: hunks.length > 0 ? hunks : undefined,
        body: hunks.length === 0 ? cut(JSON.stringify(input, null, 2)) : undefined,
      }
    }
    case 'Write':
      return { summary: `Write ${text(input.file_path)}`, hunks: [writeHunk(input.content)] }
    case 'WebFetch':
      return { summary: 'Fetch a web page', body: text(input.url) }
    case 'ExitPlanMode': {
      const plan = text(input.plan)
      return { summary: 'Approve the plan and start', plan: plan || undefined }
    }
    default:
      return { summary: request.toolName, body: cut(JSON.stringify(input, null, 2)) }
  }
}

type SendState = { kind: 'ready' } | { kind: 'sending' } | { kind: 'failed'; message: string }

// useReply sends one answer for a request; a successful one makes the card disappear with the live list.
function useReply(request: PermissionRequest) {
  const [state, setState] = useState<SendState>({ kind: 'ready' })
  const send = async (reply: PermissionReply) => {
    setState({ kind: 'sending' })
    try {
      await apiPost(`/api/permissions/${encodeURIComponent(request.id)}`, reply)
    } catch (caught) {
      const message = caught instanceof ApiError && caught.status === 410 ? 'Already answered on the computer.' : errorMessage(caught)
      setState({ kind: 'failed', message })
    }
  }
  return { state, send }
}

function permissionHeading(request: PermissionRequest, name: string): { icon: ReactNode; label: string } {
  switch (request.toolName) {
    case 'Bash':
      return { icon: <Terminal size={17} strokeWidth={2.1} aria-hidden="true" />, label: `${name} wants to run a command` }
    case 'Edit':
    case 'MultiEdit':
      return { icon: <FileDiff size={17} strokeWidth={2.1} aria-hidden="true" />, label: `${name} wants to edit a file` }
    case 'Write':
      return { icon: <FilePlus size={17} strokeWidth={2.1} aria-hidden="true" />, label: `${name} wants to write a file` }
    case 'WebFetch':
      return { icon: <Globe size={17} strokeWidth={2.1} aria-hidden="true" />, label: `${name} wants to fetch a page` }
    case 'ExitPlanMode':
      return { icon: <ClipboardList size={17} strokeWidth={2.1} aria-hidden="true" />, label: `${name} wants to start this plan` }
    default:
      return { icon: <ShieldAlert size={17} strokeWidth={2.1} aria-hidden="true" />, label: `${name} needs your OK` }
  }
}

function requestKindLabel(request: PermissionRequest): string {
  switch (request.toolName) {
    case 'Bash':
      return 'Run command'
    case 'Edit':
    case 'MultiEdit':
      return 'Edit file'
    case 'Write':
      return 'Write file'
    case 'WebFetch':
      return 'Fetch page'
    case 'ExitPlanMode':
      return 'Approve plan'
    case 'AskUserQuestion': {
      const count = questionsOf(request).length
      return count === 1 ? '1 question' : `${count} questions`
    }
    default:
      return request.toolName
  }
}

function waitingCardTitle(request: PermissionRequest): string {
  const title = request.sessionTitle?.trim()
  if (title) return title
  const input = request.toolInput ?? {}
  switch (request.toolName) {
    case 'Bash':
      return text(input.description) || 'Run a command'
    case 'Edit':
    case 'MultiEdit': {
      const path = text(input.file_path)
      const name = path.split('/').pop() || path
      return name ? `Edit ${name}` : 'Edit file'
    }
    case 'Write': {
      const path = text(input.file_path)
      const name = path.split('/').pop() || path
      return name ? `Write ${name}` : 'Write file'
    }
    case 'WebFetch':
      return 'Fetch a web page'
    case 'ExitPlanMode':
      return 'Approve plan'
    case 'AskUserQuestion': {
      const questions = questionsOf(request)
      if (questions.length === 1) {
        return questions[0].header || 'Question'
      }
      return questions.length > 0 ? `${questions.length} questions` : 'Questions'
    }
    default:
      return request.toolName
  }
}

export default function PermissionCard({
  request,
  showSession,
  variant = 'chat',
}: {
  request: PermissionRequest
  showSession?: boolean
  variant?: 'chat' | 'waiting'
}) {
  const isQuestion = request.toolName === 'AskUserQuestion'
  const run = useAttention().data?.runs[`${request.project}/${request.session}`]
  const agentId = request.agent || run?.agent || claudeAgentId
  const name = useAgentName()(agentId)
  const heading = permissionHeading(request, name)
  const { state: replyState, send: sendReply } = useReply(request)
  const sessionHref = `/p/${encodeURIComponent(request.project)}/s/${encodeURIComponent(request.session)}`

  if (variant === 'waiting') {
    const questions = isQuestion ? questionsOf(request) : []
    const singleQuickQuestion =
      isQuestion &&
      questions.length === 1 &&
      !questions[0].multiSelect &&
      questions[0].options.length >= 2 &&
      questions[0].options.length <= 4
        ? questions[0]
        : undefined
    const sending = replyState.kind === 'sending'

    return (
      <article className="waiting-card">
        <Link className="waiting-card-header" href={sessionHref}>
          <AgentBadge agent={agentId} size={30} />
          <div className="waiting-card-head-main">
            <div className="waiting-card-title truncate">{waitingCardTitle(request)}</div>
            <div className="waiting-card-meta truncate">
              {request.projectName} · {formatAgo(request.createdAt)} · {requestKindLabel(request)}
            </div>
          </div>
        </Link>

        {singleQuickQuestion ? (
          <div className="waiting-quick-question">
            <p className="waiting-quick-question-text">{singleQuickQuestion.question}</p>
            {replyState.kind === 'failed' && <p className="form-error">{replyState.message}</p>}
            <div
              className={`waiting-quick-options${singleQuickQuestion.options.length === 3 ? ' is-stacked' : ''}`}
            >
              {singleQuickQuestion.options.map((option) => (
                <button
                  key={option.label}
                  type="button"
                  className="btn btn-secondary waiting-quick-option"
                  disabled={sending}
                  onClick={() =>
                    void sendReply({
                      choice: 'allow',
                      answers: { [singleQuickQuestion.question]: option.label },
                    })
                  }
                >
                  {option.label}
                </button>
              ))}
            </div>
          </div>
        ) : isQuestion ? (
          <QuestionFlow
            request={request}
            agentId={agentId}
            agentName={name}
            sendState={replyState}
            onSend={sendReply}
            variant="waiting"
          />
        ) : (
          <ToolChoices
            request={request}
            name={name}
            canExplain={agentId === claudeAgentId}
            sendState={replyState}
            onSend={sendReply}
            variant="waiting"
          />
        )}
      </article>
    )
  }

  return (
    <section className="permission-card">
      {!isQuestion && (
        <div className="permission-heading">
          <span className="permission-heading-icon">{heading.icon}</span>
          <strong className="permission-heading-title">{heading.label}</strong>
          {showSession && <span className="permission-age">{formatAgo(request.createdAt)}</span>}
        </div>
      )}
      {isQuestion ? (
        <QuestionFlow
          request={request}
          agentId={agentId}
          agentName={name}
          sendState={replyState}
          onSend={sendReply}
        />
      ) : (
        <ToolChoices
          request={request}
          name={name}
          canExplain={agentId === claudeAgentId}
          sendState={replyState}
          onSend={sendReply}
        />
      )}
      {showSession && (
        <Link className="link-button permission-session" href={sessionHref}>
          {request.projectName} · Open chat
        </Link>
      )}
    </section>
  )
}

type ToolStep =
  | { kind: 'choosing'; planChanges: string }
  | { kind: 'reading_plan'; planChanges: string }
  | { kind: 'explaining'; message: string }

function ToolChoices({
  request,
  name,
  canExplain,
  sendState: state,
  onSend: send,
  variant = 'chat',
}: {
  request: PermissionRequest
  name: string
  canExplain: boolean
  sendState: SendState
  onSend: (reply: PermissionReply) => Promise<void>
  variant?: 'chat' | 'waiting'
}) {
  const detail = describe(request)
  const [step, setStep] = useState<ToolStep>({ kind: 'choosing', planChanges: '' })
  const [ruleState, setRuleState] = useState<SendState>({ kind: 'ready' })
  const sending = state.kind === 'sending' || ruleState.kind === 'sending'
  const suggestions = request.suggestions ?? []
  const planChanges = step.kind === 'explaining' ? '' : step.planChanges
  const bashCommand = request.toolName === 'Bash' ? text(request.toolInput?.command) : ''
  const canAlwaysAllowBash = request.toolName === 'Bash' && bashCommand.trim() !== ''
  const errorText =
    state.kind === 'failed'
      ? state.message
      : ruleState.kind === 'failed'
        ? ruleState.message
        : undefined

  const allowAlwaysWithRule = async () => {
    setRuleState({ kind: 'sending' })
    try {
      await apiPost('/api/permission-rules', {
        project: request.project,
        tool: 'Bash',
        pattern: bashCommand,
      })
    } catch (caught) {
      setRuleState({ kind: 'failed', message: errorMessage(caught) })
      return
    }
    setRuleState({ kind: 'ready' })
    await send({ choice: 'allow' })
  }

  const showSummary =
    variant === 'waiting'
      ? request.toolName !== 'Bash' && request.toolName !== 'ExitPlanMode'
      : request.toolName === 'Bash'
        ? Boolean(text(request.toolInput?.description))
        : request.toolName !== 'ExitPlanMode'

  return (
    <>
      {showSummary && <p className="permission-summary">{detail.summary}</p>}
      {detail.hunks && detail.hunks.length > 0 ? (
        <div className="permission-diff">
          <Diff hunks={detail.hunks} />
        </div>
      ) : detail.plan ? (
        <PlanView
          plan={detail.plan}
          changes={planChanges}
          onChangesChange={(value) =>
            setStep({ kind: step.kind === 'reading_plan' ? 'reading_plan' : 'choosing', planChanges: value })
          }
          open={step.kind === 'reading_plan'}
          onOpenChange={(open) => setStep({ kind: open ? 'reading_plan' : 'choosing', planChanges })}
          sending={sending}
          error={errorText}
          onApprove={() => send({ choice: 'allow' })}
          onSendChanges={() => send({ choice: 'deny', message: `I want changes to the plan: ${planChanges.trim()}` })}
        />
      ) : (
        detail.body && <pre className="permission-body">{detail.body}</pre>
      )}
      {errorText && <p className="form-error">{errorText}</p>}
      {step.kind === 'explaining' ? (
        <form
          className="answer-explain"
          onSubmit={(event) => {
            event.preventDefault()
            send({ choice: 'deny', message: step.message })
          }}
        >
          <textarea
            autoFocus
            rows={3}
            placeholder={`What should ${name} do instead?`}
            value={step.message}
            onChange={(event) => setStep({ kind: 'explaining', message: event.target.value })}
          />
          <div className="permission-decision-row">
            <button
              type="button"
              className="btn permission-deny-btn"
              disabled={sending}
              onClick={() => setStep({ kind: 'choosing', planChanges: '' })}
            >
              Back
            </button>
            <button type="submit" className="btn btn-primary permission-allow-btn" disabled={sending || step.message.trim() === ''}>
              Send to {name}
            </button>
          </div>
        </form>
      ) : (
        <>
          <div className={`permission-decision-row${variant === 'waiting' ? ' is-weighted' : ''}`}>
            <button type="button" className="btn permission-deny-btn" disabled={sending} onClick={() => send({ choice: 'deny' })}>
              Deny
            </button>
            <button type="button" className="btn btn-primary permission-allow-btn" disabled={sending} onClick={() => send({ choice: 'allow' })}>
              <Check size={16} strokeWidth={2.5} aria-hidden="true" />
              <span>Allow</span>
            </button>
          </div>
          {(canAlwaysAllowBash || suggestions.length > 0 || canExplain) && (
            <div className="permission-secondary-actions">
              {canAlwaysAllowBash && (
                <button
                  type="button"
                  className="permission-always-btn"
                  disabled={sending}
                  onClick={() => void allowAlwaysWithRule()}
                >
                  Always allow this in this project
                </button>
              )}
              {suggestions.map((suggestion, index) => (
                <button
                  key={index}
                  type="button"
                  className="permission-always-btn"
                  disabled={sending}
                  title={suggestion.label}
                  onClick={() => send({ choice: 'allow_always', suggestion: index })}
                >
                  {suggestions.length === 1 ? `Always allow in ${request.projectName}` : suggestion.label}
                </button>
              ))}
              {canExplain && (
                <button
                  type="button"
                  className="permission-always-btn"
                  disabled={sending}
                  onClick={() => setStep({ kind: 'explaining', message: '' })}
                >
                  Deny and tell {name} what to do instead
                </button>
              )}
            </div>
          )}
        </>
      )}
    </>
  )
}
