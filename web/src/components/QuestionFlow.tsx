import { Check, ChevronLeft, ChevronRight, ListChecks, Pencil, X } from 'lucide-react'
import { useEffect, useReducer, useState } from 'react'
import { createPortal } from 'react-dom'
import { ApiError, apiPut, errorMessage } from '../api'
import Sheet from '../chat/Sheet'
import type { PermissionReply, PermissionRequest } from '../types'
import AgentBadge from './AgentBadge'
import { type Question, questionsOf } from './questionHelpers'
import './questionFlow.css'

type Selection = { labels: string[]; other: string | null }
const emptySelection: Selection = { labels: [], other: null }

function selectionsFromDraft(
  questions: Question[],
  draftAnswers?: Record<string, string>,
): Record<string, Selection> {
  if (!draftAnswers) return {}
  const result: Record<string, Selection> = {}
  for (const question of questions) {
    const raw = draftAnswers[question.question]
    if (typeof raw !== 'string' || raw.trim() === '') continue
    const trimmed = raw.trim()
    const optionLabels = question.options.map((option) => option.label)
    if (optionLabels.includes(trimmed)) {
      result[question.question] = { labels: [trimmed], other: null }
      continue
    }
    if (question.multiSelect) {
      const parts = trimmed.split(', ')
      const matchedLabels: string[] = []
      const otherParts: string[] = []
      for (const part of parts) {
        if (optionLabels.includes(part) && !matchedLabels.includes(part)) {
          matchedLabels.push(part)
        } else if (part.trim() !== '') {
          otherParts.push(part)
        }
      }
      result[question.question] = {
        labels: matchedLabels,
        other: otherParts.length > 0 ? otherParts.join(', ') : null,
      }
    } else {
      result[question.question] = { labels: [], other: trimmed }
    }
  }
  return result
}

function nonEmptyAnswers(answers: Record<string, string>): Record<string, string> {
  return Object.fromEntries(Object.entries(answers).filter(([, value]) => value !== ''))
}

function answerText(question: Question, selection: Selection): string {
  const labels = question.options
    .map((option) => option.label)
    .filter((label) => selection.labels.includes(label))
  const other = selection.other?.trim()
  return [...labels, ...(other ? [other] : [])].join(', ')
}

function selectedCount(question: Question, selection: Selection): number {
  const optionCount = question.options.filter((option) => selection.labels.includes(option.label)).length
  const otherCount = selection.other?.trim() ? 1 : 0
  return optionCount + otherCount
}

type FlowState = {
  view: 'closed' | 'question' | 'review'
  step: number
  jumpOpen: boolean
  selections: Record<string, Selection>
}

type FlowAction =
  | { type: 'open'; step: number }
  | { type: 'close' }
  | { type: 'set_jump'; open: boolean }
  | { type: 'go_to'; step: number }
  | { type: 'go_review' }
  | { type: 'next'; total: number }
  | { type: 'back'; total: number }
  | { type: 'sync_draft'; selections: Record<string, Selection> }
  | { type: 'pick_option'; question: Question; label: string }
  | { type: 'toggle_other'; question: Question }
  | { type: 'set_other'; question: Question; value: string }

function flowReducer(state: FlowState, action: FlowAction): FlowState {
  switch (action.type) {
    case 'open':
      return { ...state, view: 'question', step: action.step, jumpOpen: false }
    case 'close':
      return { ...state, view: 'closed', jumpOpen: false }
    case 'set_jump':
      return { ...state, jumpOpen: action.open }
    case 'go_to':
      return { ...state, view: 'question', step: action.step, jumpOpen: false }
    case 'go_review':
      return { ...state, view: 'review', jumpOpen: false }
    case 'sync_draft':
      return { ...state, selections: action.selections }
    case 'next':
      if (state.step + 1 >= action.total) {
        return { ...state, view: 'review', jumpOpen: false }
      }
      return { ...state, view: 'question', step: state.step + 1 }
    case 'back':
      if (state.view === 'review') {
        return { ...state, view: 'question', step: Math.max(0, action.total - 1) }
      }
      return { ...state, step: Math.max(0, state.step - 1) }
    case 'pick_option': {
      const current = state.selections[action.question.question] ?? emptySelection
      const next: Selection = action.question.multiSelect
        ? {
            ...current,
            labels: current.labels.includes(action.label)
              ? current.labels.filter((chosen) => chosen !== action.label)
              : [...current.labels, action.label],
          }
        : { labels: [action.label], other: null }
      return {
        ...state,
        selections: { ...state.selections, [action.question.question]: next },
      }
    }
    case 'toggle_other': {
      const current = state.selections[action.question.question] ?? emptySelection
      const next: Selection = action.question.multiSelect
        ? { ...current, other: current.other === null ? '' : null }
        : { labels: [], other: current.other ?? '' }
      return {
        ...state,
        selections: { ...state.selections, [action.question.question]: next },
      }
    }
    case 'set_other': {
      const current = state.selections[action.question.question] ?? emptySelection
      return {
        ...state,
        selections: {
          ...state.selections,
          [action.question.question]: { ...current, other: action.value },
        },
      }
    }
  }
}

type SendState = { kind: 'ready' } | { kind: 'sending' } | { kind: 'failed'; message: string }
type DraftState = { kind: 'idle' } | { kind: 'saving' } | { kind: 'failed'; message: string }

type QuestionFlowProps = {
  request: PermissionRequest
  agentId: string
  agentName: string
  sendState: SendState
  onSend: (reply: PermissionReply) => Promise<void>
  variant?: 'inline' | 'waiting'
}

export default function QuestionFlow({
  request,
  agentId,
  agentName,
  sendState,
  onSend,
  variant = 'inline',
}: QuestionFlowProps) {
  const questions = questionsOf(request)
  const draftKey = JSON.stringify(request.draftAnswers ?? {})
  const [syncedDraftKey, setSyncedDraftKey] = useState(draftKey)
  const [draftState, setDraftState] = useState<DraftState>({ kind: 'idle' })
  const [state, dispatch] = useReducer(flowReducer, undefined, () => ({
    view: 'closed' as const,
    step: 0,
    jumpOpen: false,
    selections: selectionsFromDraft(questions, request.draftAnswers),
  }))

  if (draftKey !== syncedDraftKey) {
    setSyncedDraftKey(draftKey)
    if (state.view === 'closed') {
      dispatch({ type: 'sync_draft', selections: selectionsFromDraft(questions, request.draftAnswers) })
    }
  }

  const sending = sendState.kind === 'sending'
  const savingDraft = draftState.kind === 'saving'
  const busy = sending || savingDraft
  const hasSavedDraft = Object.values(request.draftAnswers ?? {}).some((value) => value.trim() !== '')

  useEffect(() => {
    if (state.view === 'closed') return
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !state.jumpOpen) {
        dispatch({ type: 'close' })
      }
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [state.view, state.jumpOpen])

  if (questions.length === 0) {
    return <p className="form-error">Ducorin couldn't show this question here. Answer it on your computer.</p>
  }

  const selectionOf = (question: Question) => state.selections[question.question] ?? emptySelection
  const answerOf = (question: Question) => answerText(question, selectionOf(question))
  const answeredCount = questions.filter((question) => answerOf(question) !== '').length
  const firstUnanswered = questions.findIndex((question) => answerOf(question) === '')
  const answers = Object.fromEntries(questions.map((question) => [question.question, answerOf(question)]))
  const headersSummary = questions
    .map((question, index) => question.header || `Question ${index + 1}`)
    .join(' · ')

  const openFlow = () => {
    setDraftState({ kind: 'idle' })
    if (firstUnanswered === -1 && questions.length > 1) {
      dispatch({ type: 'go_review' })
    } else {
      dispatch({ type: 'open', step: firstUnanswered === -1 ? 0 : firstUnanswered })
    }
  }

  const saveForLater = async () => {
    setDraftState({ kind: 'saving' })
    try {
      await apiPut(`/api/permissions/${encodeURIComponent(request.id)}/draft`, {
        answers: nonEmptyAnswers(answers),
      })
      setDraftState({ kind: 'idle' })
      dispatch({ type: 'close' })
    } catch (caught) {
      const message =
        caught instanceof ApiError && caught.status === 410
          ? 'Already answered on the computer.'
          : errorMessage(caught)
      setDraftState({ kind: 'failed', message })
    }
  }

  const skip = () => onSend({ choice: 'deny', message: 'I would rather not answer this now.' })

  const inlineButtonLabel =
    answeredCount === 0
      ? questions.length === 1
        ? 'Answer question'
        : `Answer ${questions.length} questions`
      : answeredCount < questions.length
        ? `Answer questions · ${answeredCount} of ${questions.length} done`
        : 'Review and send answers'

  const waitingButtonLabel =
    answeredCount === questions.length && questions.length > 0
      ? 'Review and send answers'
      : questions.length === 1
        ? 'Answer question'
        : `Answer ${questions.length} questions`

  const activeQuestion = state.view === 'question' ? questions[state.step] : undefined

  return (
    <>
      {variant === 'waiting' ? (
        <div className="qf-waiting">
          <p className="qf-inline-summary">{headersSummary}</p>
          {answeredCount > 0 && (
            <div className="qf-waiting-progress">
              <div className="qf-progress" aria-label={`${answeredCount} of ${questions.length} answered`}>
                {questions.map((question, index) => {
                  const done = answerOf(question) !== ''
                  return (
                    <span
                      key={question.question || index}
                      className={`qf-progress-seg${done ? ' is-done' : ''}`}
                    />
                  )
                })}
              </div>
              <span className="qf-waiting-progress-label">
                {answeredCount} of {questions.length} done
              </span>
            </div>
          )}
          {sendState.kind === 'failed' && state.view === 'closed' && (
            <p className="form-error qf-inline-error">{sendState.message}</p>
          )}
          <button
            type="button"
            className="btn btn-primary btn-block qf-inline-btn"
            onClick={openFlow}
          >
            <span>{waitingButtonLabel}</span>
            <ChevronRight size={17} strokeWidth={2.2} aria-hidden="true" />
          </button>
        </div>
      ) : (
        <div className="qf-inline">
          <div className="qf-inline-heading">
            <ListChecks size={17} strokeWidth={2.1} aria-hidden="true" />
            <strong>
              {agentName} has {questions.length} {questions.length === 1 ? 'question' : 'questions'}
            </strong>
          </div>
          <p className="qf-inline-summary">{headersSummary}</p>
          <div className="qf-progress" aria-label={`${answeredCount} of ${questions.length} answered`}>
            {questions.map((question, index) => {
              const done = answerOf(question) !== ''
              return (
                <span
                  key={question.question || index}
                  className={`qf-progress-seg${done ? ' is-done' : ''}`}
                />
              )
            })}
          </div>
          {sendState.kind === 'failed' && state.view === 'closed' && (
            <p className="form-error qf-inline-error">{sendState.message}</p>
          )}
          <button
            type="button"
            className="btn btn-primary btn-block qf-inline-btn"
            onClick={openFlow}
          >
            {inlineButtonLabel}
          </button>
        </div>
      )}

      {state.view !== 'closed' &&
        createPortal(
          <div className="qf-overlay" role="dialog" aria-modal="true" aria-label="Questions">
            <header className="qf-header">
              <button
                type="button"
                className="icon-button"
                onClick={() => dispatch({ type: 'close' })}
                aria-label="Close questions"
              >
                <X size={22} strokeWidth={1.9} aria-hidden="true" />
              </button>
              <div className="qf-header-main">
                <div className="qf-header-title">
                  {state.view === 'review'
                    ? 'Review answers'
                    : `Question ${state.step + 1} of ${questions.length}`}
                </div>
                <div className="qf-header-sub truncate">
                  {state.view === 'review'
                    ? `${answeredCount} of ${questions.length} answered`
                    : request.projectName}
                </div>
              </div>
              {state.view === 'question' && (
                <div className="qf-agent-pill">
                  <AgentBadge agent={agentId} size={20} />
                  <span>{agentName}</span>
                </div>
              )}
            </header>

            <button
              type="button"
              className="qf-progress-btn"
              onClick={() => dispatch({ type: 'set_jump', open: true })}
              aria-label="Open list of all questions"
            >
              <div className="qf-progress">
                {questions.map((question, index) => {
                  const done = answerOf(question) !== ''
                  const current = state.view === 'question' && index === state.step
                  const segClass = [
                    'qf-progress-seg',
                    current ? 'is-current' : done ? 'is-done' : '',
                  ]
                    .filter(Boolean)
                    .join(' ')
                  return <span key={question.question || index} className={segClass} />
                })}
              </div>
            </button>

            <div className="qf-body">
              {activeQuestion ? (
                <div className="qf-question-screen">
                  <div className="qf-tag">
                    {activeQuestion.header || `Question ${state.step + 1}`}
                  </div>
                  <h2 className="qf-question-title">{activeQuestion.question}</h2>
                  <p className="qf-question-hint">
                    {activeQuestion.multiSelect
                      ? (() => {
                          const count = selectedCount(activeQuestion, selectionOf(activeQuestion))
                          return count > 0
                            ? `Select all that apply · ${count} selected`
                            : 'Select all that apply'
                        })()
                      : 'Choose one'}
                  </p>

                  <div className="qf-options" role={activeQuestion.multiSelect ? 'group' : 'radiogroup'}>
                    {activeQuestion.options.map((option) => {
                      const selected = selectionOf(activeQuestion).labels.includes(option.label)
                      return (
                        <button
                          key={option.label}
                          type="button"
                          role={activeQuestion.multiSelect ? 'checkbox' : 'radio'}
                          aria-checked={selected}
                          disabled={sending}
                          className={`qf-option${selected ? ' is-selected' : ''}`}
                          onClick={() =>
                            dispatch({ type: 'pick_option', question: activeQuestion, label: option.label })
                          }
                        >
                          <div className="qf-option-text">
                            <span className="qf-option-title">{option.label}</span>
                            {option.description && (
                              <span className="qf-option-desc">{option.description}</span>
                            )}
                          </div>
                          <span
                            className={`qf-indicator${activeQuestion.multiSelect ? ' is-checkbox' : ' is-radio'}${selected ? ' is-checked' : ''}`}
                            aria-hidden="true"
                          >
                            {selected && <Check size={14} strokeWidth={3} />}
                          </span>
                        </button>
                      )
                    })}

                    <button
                      type="button"
                      role={activeQuestion.multiSelect ? 'checkbox' : 'radio'}
                      aria-checked={selectionOf(activeQuestion).other !== null}
                      disabled={sending}
                      className={`qf-option${selectionOf(activeQuestion).other !== null ? ' is-selected' : ''}`}
                      onClick={() => dispatch({ type: 'toggle_other', question: activeQuestion })}
                    >
                      <div className="qf-option-text">
                        <span className="qf-option-title">Other…</span>
                        <span className="qf-option-desc">Type your own answer</span>
                      </div>
                      <span
                        className={`qf-indicator${activeQuestion.multiSelect ? ' is-checkbox' : ' is-radio'}${selectionOf(activeQuestion).other !== null ? ' is-checked' : ''}`}
                        aria-hidden="true"
                      >
                        {selectionOf(activeQuestion).other !== null && <Check size={14} strokeWidth={3} />}
                      </span>
                    </button>

                    {selectionOf(activeQuestion).other !== null && (
                      <div className="qf-other-wrap">
                        <input
                          type="text"
                          className="qf-other-input"
                          autoFocus
                          enterKeyHint={state.step + 1 >= questions.length ? 'done' : 'next'}
                          placeholder="Type your answer"
                          value={selectionOf(activeQuestion).other ?? ''}
                          onChange={(event) =>
                            dispatch({
                              type: 'set_other',
                              question: activeQuestion,
                              value: event.target.value,
                            })
                          }
                          onKeyDown={(event) => {
                            if (event.key === 'Enter') {
                              event.preventDefault()
                              dispatch({ type: 'next', total: questions.length })
                            }
                          }}
                        />
                      </div>
                    )}
                  </div>
                </div>
              ) : (
                <div className="qf-review">
                  {questions.map((question, index) => {
                    const value = answerOf(question)
                    const label = question.header || `Question ${index + 1}`
                    return (
                      <button
                        key={question.question || index}
                        type="button"
                        className="qf-review-row"
                        onClick={() => dispatch({ type: 'go_to', step: index })}
                      >
                        <div className="qf-review-main">
                          <span className="qf-review-label">{label}</span>
                          {value ? (
                            <span className="qf-review-answer">{value}</span>
                          ) : (
                            <span className="qf-review-missing">Not answered yet · tap to answer</span>
                          )}
                        </div>
                        <Pencil size={17} strokeWidth={1.85} className="qf-review-edit" aria-hidden="true" />
                      </button>
                    )
                  })}
                  <div className="qf-review-skip-wrap">
                    <button
                      type="button"
                      className="btn btn-ghost btn-sm"
                      disabled={sending}
                      onClick={skip}
                    >
                      Skip answering these questions
                    </button>
                  </div>
                </div>
              )}
            </div>

            <footer className="qf-footer">
              {sendState.kind === 'failed' && <p className="form-error qf-footer-error">{sendState.message}</p>}
              {draftState.kind === 'failed' && <p className="form-error qf-footer-error">{draftState.message}</p>}
              {state.view === 'question' ? (
                <div className="qf-footer-row">
                  {state.step > 0 ? (
                    <button
                      type="button"
                      className="btn btn-secondary qf-back-btn"
                      disabled={busy}
                      onClick={() => dispatch({ type: 'back', total: questions.length })}
                    >
                      <ChevronLeft size={17} strokeWidth={2.1} aria-hidden="true" />
                      <span>Back</span>
                    </button>
                  ) : (
                    <button
                      type="button"
                      className="btn btn-secondary qf-back-btn"
                      disabled={busy}
                      onClick={skip}
                    >
                      Skip
                    </button>
                  )}
                  <button
                    type="button"
                    className="btn btn-primary qf-next-btn"
                    disabled={busy}
                    onClick={() => dispatch({ type: 'next', total: questions.length })}
                  >
                    {state.step + 1 >= questions.length ? 'Review' : 'Next'}
                  </button>
                </div>
              ) : (
                <div className="qf-footer-row">
                  <button
                    type="button"
                    className="btn btn-secondary qf-save-btn"
                    disabled={busy || (answeredCount === 0 && !hasSavedDraft)}
                    onClick={() => void saveForLater()}
                  >
                    {savingDraft ? 'Saving…' : 'Save for later'}
                  </button>
                  {firstUnanswered === -1 ? (
                    <button
                      type="button"
                      className="btn btn-primary qf-next-btn"
                      disabled={busy}
                      onClick={() => onSend({ choice: 'allow', answers })}
                    >
                      <Check size={17} strokeWidth={2.4} aria-hidden="true" />
                      <span>
                        {sending
                          ? 'Sending…'
                          : questions.length === 1
                            ? 'Send 1 answer'
                            : `Send ${questions.length} answers`}
                      </span>
                    </button>
                  ) : (
                    <button
                      type="button"
                      className="btn btn-primary qf-next-btn"
                      disabled={busy}
                      onClick={() => dispatch({ type: 'go_to', step: firstUnanswered })}
                    >
                      Answer “{questions[firstUnanswered].header || `Question ${firstUnanswered + 1}`}” first
                    </button>
                  )}
                </div>
              )}
            </footer>

            {state.jumpOpen && (
              <Sheet title="All questions" onClose={() => dispatch({ type: 'set_jump', open: false })}>
                <div className="qf-jump-list">
                  {questions.map((question, index) => {
                    const value = answerOf(question)
                    const isCurrent = state.view === 'question' && index === state.step
                    const title = `${index + 1}. ${question.header || question.question}`
                    const sub = value || (isCurrent ? 'Answering now' : 'Not answered')
                    return (
                      <button
                        key={question.question || index}
                        type="button"
                        className="qf-jump-row"
                        onClick={() => dispatch({ type: 'go_to', step: index })}
                      >
                        <span className={`qf-jump-circle${value ? ' is-done' : ''}`} aria-hidden="true">
                          {value && <Check size={14} strokeWidth={3} />}
                        </span>
                        <div className="ui-row-main">
                          <div className="ui-row-title">{title}</div>
                          <div className="ui-row-sub">{sub}</div>
                        </div>
                        <ChevronRight size={17} strokeWidth={1.9} className="ui-row-chevron" aria-hidden="true" />
                      </button>
                    )
                  })}
                </div>
              </Sheet>
            )}
          </div>,
          document.body,
        )}
    </>
  )
}
