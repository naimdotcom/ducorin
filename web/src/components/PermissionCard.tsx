import { type ReactNode, useState } from 'react'
import { Link } from 'wouter'
import { ApiError, apiPost, errorMessage } from '../api'
import '../chat/chat.css'
import Diff from '../chat/Diff'
import { formatAgo } from '../format'
import type { Hunk, PermissionReply, PermissionRequest } from '../types'
import PlanView from './PlanView'
import './permissionCard.css'
import { agentName, claudeAgentId, useAgent } from '../chat/useAgent'
import { useAttention } from '../live'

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

export default function PermissionCard({ request, showSession }: { request: PermissionRequest; showSession?: boolean }) {
  const isQuestion = request.toolName === 'AskUserQuestion'
  const run = useAttention().data?.runs[`${request.project}/${request.session}`]
  const agent = useAgent(run?.agent || claudeAgentId)
  const name = agentName(agent)
  return (
    <section className="permission-card">
      <div className="permission-heading">
        <span className="permission-dot" />
        <strong>{isQuestion ? `${request.projectName} asks you` : `${name} needs your OK`}</strong>
        <span className="hint">{formatAgo(request.createdAt)}</span>
      </div>
      {isQuestion ? <QuestionForm request={request} /> : <ToolChoices request={request} name={name} canExplain={!run?.agent} />}
      {showSession && (
        <Link className="link-button permission-session" href={`/p/${encodeURIComponent(request.project)}/s/${encodeURIComponent(request.session)}`}>
          Open session
        </Link>
      )}
    </section>
  )
}

type ToolStep =
  | { kind: 'choosing'; planChanges: string }
  | { kind: 'reading_plan'; planChanges: string }
  | { kind: 'explaining'; message: string }

// ToolChoices offers what Claude Code's own dialog offers: yes, yes and don't ask again, no, or no with a reason.
function ToolChoices({ request, name, canExplain }: { request: PermissionRequest; name: string; canExplain: boolean }) {
  const detail = describe(request)
  const { state, send } = useReply(request)
  const [step, setStep] = useState<ToolStep>({ kind: 'choosing', planChanges: '' })
  const sending = state.kind === 'sending'
  const suggestions = request.suggestions ?? []
  const planChanges = step.kind === 'explaining' ? '' : step.planChanges

  return (
    <>
      <p className="permission-summary">{detail.summary}</p>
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
          error={state.kind === 'failed' ? state.message : undefined}
          onApprove={() => send({ choice: 'allow' })}
          onSendChanges={() => send({ choice: 'deny', message: `I want changes to the plan: ${planChanges.trim()}` })}
        />
      ) : (
        detail.body && <pre className="permission-body">{detail.body}</pre>
      )}
      {state.kind === 'failed' && <p className="form-error">{state.message}</p>}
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
          <div className="permission-actions">
            <button type="submit" className="primary-button" disabled={sending || step.message.trim() === ''}>
              Send to {name}
            </button>
            <button
              type="button"
              className="secondary-button"
              disabled={sending}
              onClick={() => setStep({ kind: 'choosing', planChanges: '' })}
            >
              Back
            </button>
          </div>
        </form>
      ) : (
        <div className="answer-list">
          <AnswerButton number={1} disabled={sending} onClick={() => send({ choice: 'allow' })}>
            Yes
          </AnswerButton>
          {suggestions.map((suggestion, index) => (
            <AnswerButton key={index} number={index + 2} disabled={sending} onClick={() => send({ choice: 'allow_always', suggestion: index })}>
              {suggestion.label}
            </AnswerButton>
          ))}
          <AnswerButton number={suggestions.length + 2} disabled={sending} onClick={() => send({ choice: 'deny' })}>
            No
          </AnswerButton>
          {/* Other agents take a yes or a no, with no room for a reason. */}
          {canExplain && (
            <AnswerButton number={suggestions.length + 3} disabled={sending} onClick={() => setStep({ kind: 'explaining', message: '' })}>
              No, and tell {name} what to do instead
            </AnswerButton>
          )}
        </div>
      )}
    </>
  )
}

function AnswerButton({ number, disabled, selected, onClick, children, description }: {
  number?: number
  disabled?: boolean
  selected?: boolean
  onClick: () => void
  children: ReactNode
  description?: string
}) {
  return (
    <button type="button" className="answer-option" aria-pressed={selected} disabled={disabled} onClick={onClick}>
      {number !== undefined && <span className="answer-number">{number}.</span>}
      <span className="answer-text">
        {children}
        {description && <span className="answer-description">{description}</span>}
      </span>
    </button>
  )
}

type Question = {
  question: string
  header?: string
  options: { label: string; description?: string }[]
  multiSelect?: boolean
}

function questionsOf(request: PermissionRequest): Question[] {
  const questions = request.toolInput?.questions
  return Array.isArray(questions) ? (questions as Question[]).filter((question) => typeof question?.question === 'string') : []
}

// other is null until "Other" is picked, then holds the typed answer.
type Selection = { labels: string[]; other: string | null }

const emptySelection: Selection = { labels: [], other: null }

// answerText is what Claude Code expects: the chosen labels, comma-joined when several, in the order offered.
function answerText(question: Question, selection: Selection): string {
  const labels = question.options.map((option) => option.label).filter((label) => selection.labels.includes(label))
  const other = selection.other?.trim()
  return [...labels, ...(other ? [other] : [])].join(', ')
}

// QuestionForm works like Claude Code's own question dialog: one question at a time with tabs to move
// between them, and a last Submit tab that shows every answer before sending.
function QuestionForm({ request }: { request: PermissionRequest }) {
  const questions = questionsOf(request)
  const { state, send } = useReply(request)
  const [selections, setSelections] = useState<Record<string, Selection>>({})
  // step is a question's index, or questions.length for the Submit tab.
  const [step, setStep] = useState(0)
  const sending = state.kind === 'sending'
  const submitStep = questions.length

  const selectionOf = (question: Question) => selections[question.question] ?? emptySelection
  const update = (question: Question, selection: Selection) =>
    setSelections((current) => ({ ...current, [question.question]: selection }))
  const answerOf = (question: Question) => answerText(question, selectionOf(question))

  const pick = (question: Question, label: string) => {
    const current = selectionOf(question)
    if (!question.multiSelect) {
      update(question, { labels: [label], other: null })
      setStep(step + 1)
      return
    }
    const labels = current.labels.includes(label) ? current.labels.filter((chosen) => chosen !== label) : [...current.labels, label]
    update(question, { ...current, labels })
  }

  const pickOther = (question: Question) => {
    const current = selectionOf(question)
    if (!question.multiSelect) {
      update(question, { labels: [], other: current.other ?? '' })
      return
    }
    update(question, { ...current, other: current.other === null ? '' : null })
  }

  const answers = Object.fromEntries(questions.map((question) => [question.question, answerOf(question)]))
  const firstUnanswered = questions.findIndex((question) => answerOf(question) === '')
  const skip = () => send({ choice: 'deny', message: 'I would rather not answer this now.' })

  if (questions.length === 0) {
    return <p className="form-error">This question could not be read. Answer it at the computer.</p>
  }

  const question = questions[step]
  return (
    <div className="question-form">
      <nav className="question-tabs" aria-label="Questions">
        {questions.map((each, index) => (
          <button
            key={each.question}
            type="button"
            className="question-tab"
            aria-current={index === step ? 'step' : undefined}
            onClick={() => setStep(index)}
          >
            <span aria-hidden="true">{answerOf(each) === '' ? '○' : '✓'}</span> {each.header || `Question ${index + 1}`}
          </button>
        ))}
        <button type="button" className="question-tab" aria-current={step === submitStep ? 'step' : undefined} onClick={() => setStep(submitStep)}>
          Submit
        </button>
      </nav>

      {question ? (
        <fieldset key={question.question} className="question">
          <legend>
            <span className="question-text">{question.question}</span>
            {question.multiSelect && <span className="hint">Choose any</span>}
          </legend>
          <div className="answer-list">
            {question.options.map((option, index) => (
              <AnswerButton
                key={option.label}
                number={index + 1}
                selected={selectionOf(question).labels.includes(option.label)}
                disabled={sending}
                description={option.description}
                onClick={() => pick(question, option.label)}
              >
                {option.label}
              </AnswerButton>
            ))}
            <AnswerButton number={question.options.length + 1} selected={selectionOf(question).other !== null} disabled={sending} onClick={() => pickOther(question)}>
              Other: type your own answer
            </AnswerButton>
            {selectionOf(question).other !== null && (
              <input
                className="answer-other"
                autoFocus
                enterKeyHint="next"
                placeholder="Type your answer"
                value={selectionOf(question).other ?? ''}
                onChange={(event) => update(question, { ...selectionOf(question), other: event.target.value })}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') {
                    event.preventDefault()
                    setStep(step + 1)
                  }
                }}
              />
            )}
          </div>
        </fieldset>
      ) : (
        <div className="question-review">
          {questions.map((each, index) => (
            <button key={each.question} type="button" className="review-row" onClick={() => setStep(index)}>
              <span className="review-question">{each.question}</span>
              {answerOf(each) === '' ? <span className="review-missing">Not answered yet, tap to answer</span> : <span className="review-answer">{answerOf(each)}</span>}
            </button>
          ))}
        </div>
      )}

      {state.kind === 'failed' && <p className="form-error">{state.message}</p>}
      <div className="permission-actions">
        {step > 0 && (
          <button type="button" className="secondary-button" disabled={sending} onClick={() => setStep(step - 1)}>
            Back
          </button>
        )}
        {step < submitStep ? (
          <button type="button" className="primary-button" disabled={sending} onClick={() => setStep(step + 1)}>
            Next
          </button>
        ) : firstUnanswered === -1 ? (
          <button type="button" className="primary-button" disabled={sending} onClick={() => send({ choice: 'allow', answers })}>
            {sending ? 'Sending…' : questions.length > 1 ? 'Send answers' : 'Send answer'}
          </button>
        ) : (
          <button type="button" className="primary-button" onClick={() => setStep(firstUnanswered)}>
            Answer “{questions[firstUnanswered].header || `Question ${firstUnanswered + 1}`}” first
          </button>
        )}
        <button type="button" className="link-button question-skip" disabled={sending} onClick={skip}>
          Skip
        </button>
      </div>
    </div>
  )
}
