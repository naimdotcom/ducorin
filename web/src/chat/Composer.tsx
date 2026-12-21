import {
  ArrowUp,
  AtSign,
  Bookmark,
  Check,
  ChevronDown,
  ChevronUp,
  Command,
  Image as ImageIcon,
  Mic,
  Plus,
  Search,
  Sparkles,
  Square,
} from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState, type ClipboardEvent } from 'react'
import { errorMessage, useApi } from '../api'
import { useCapabilities } from '../live'
import type { Agent, OutgoingMessage, RunSettings, SessionStatus, SlashCommand } from '../types'
import { preloadWhistleIfCached, resolveVoiceEngine, useDictation, type SpeechStatus } from '../voice'
import { maxImages, prepareImage, type PendingImage } from './images'
import './micRing.css'
import PromptsSheet, { type SavedPrompt } from './PromptsSheet'
import { effortLabel, modeLabel, modelLabel, modelValue, offeredModes, selectedModel } from './runSettings'
import Sheet from './Sheet'
import { agentName, offers } from './useAgent'

type SendState = { kind: 'ready' } | { kind: 'sending' } | { kind: 'failed'; message: string }
type Panel = 'none' | 'settings' | 'add' | 'prompts' | 'new_prompt'

export type ComposerNote = { kind: 'warning' | 'error'; text: string }

type Props = {
  projectId: string
  // Who runs this chat; the composer is shown only once that is known and ready.
  agent: Agent
  draftKey: string
  settings: RunSettings
  activeModel?: string
  context?: { used: number; window: number }
  status: SessionStatus | undefined
  notes: ComposerNote[]
  // blocked stops sending, e.g. while VS Code works on the same chat.
  blocked: boolean
  showSettingsRow?: boolean
  placeholder?: string
  onSettingsChange: (settings: RunSettings) => Promise<unknown>
  submit: (message: OutgoingMessage) => Promise<unknown>
  // stop is given while Ducorin's agent is working on this chat.
  stop?: () => Promise<unknown>
  onNewChat: () => void
}

// Commands the phone answers itself instead of sending them to the agent.
const localCommands: SlashCommand[] = [
  { name: 'model', description: 'Choose model and effort', argumentHint: '' },
  { name: 'mode', description: 'Change permission mode', argumentHint: '' },
  { name: 'clear', description: 'Start a new chat', argumentHint: '' },
]

// On a touch keyboard Enter makes a new line and the button sends; with a real keyboard Enter sends.
const touchKeyboard = matchMedia('(pointer: coarse)').matches
const collapsedModelCount = 4

function fitHeight(input: HTMLTextAreaElement | null) {
  if (!input) return
  input.style.height = 'auto'
  input.style.height = `${input.scrollHeight}px`
}

function matchCommands(commands: SlashCommand[], query: string): SlashCommand[] {
  const lower = query.toLowerCase()
  const seen = new Set<string>()
  const all = commands.filter((command) => {
    if (seen.has(command.name)) return false
    seen.add(command.name)
    return command.name.toLowerCase().includes(lower)
  })
  return all.sort((a, b) => Number(!a.name.toLowerCase().startsWith(lower)) - Number(!b.name.toLowerCase().startsWith(lower)))
}

// Dictated words are added after what was typed, with a space between.
function joinSpoken(typed: string, spoken: string): string {
  const words = spoken.trimStart()
  if (words === '') return typed
  if (typed === '' || /\s$/.test(typed)) return typed + words
  return `${typed} ${words}`
}

export default function Composer(props: Props) {
  const {
    projectId,
    agent,
    draftKey,
    settings,
    activeModel,
    context,
    status,
    notes,
    blocked,
    showSettingsRow = true,
    placeholder,
    onSettingsChange,
    submit,
    stop,
    onNewChat,
  } = props
  const projectPath = `/api/projects/${encodeURIComponent(projectId)}`
  const [text, setText] = useState(() => localStorage.getItem(draftKey) ?? '')
  const [caret, setCaret] = useState(() => text.length)
  const [images, setImages] = useState<PendingImage[]>([])
  const [state, setState] = useState<SendState>({ kind: 'ready' })
  const [panel, setPanel] = useState<Panel>('none')
  const [modelQuery, setModelQuery] = useState('')
  const [modelsExpanded, setModelsExpanded] = useState(false)
  const [capabilitiesWanted, setCapabilitiesWanted] = useState(false)
  const input = useRef<HTMLTextAreaElement>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const micButton = useRef<HTMLButtonElement>(null)
  const pendingCaret = useRef<number | null>(null)
  const typedBeforeDictation = useRef('')

  const effortChoices = agent.features.effort?.choices ?? []
  const imageLimit = agent.features.images?.maxCount || maxImages
  const speech = useApi<SpeechStatus>('/api/speech')
  // Until the computer says whether Whistle is there, a tap must not silently fall back to the browser engine.
  const voiceEngine = speech.loading && !speech.data ? null : resolveVoiceEngine(speech.data)
  // An agent that reports its own modes has to be asked before the mode in use can be named.
  const needed = capabilitiesWanted || agent.features.modes?.from === 'agent'
  const agentQuery = `?agent=${encodeURIComponent(agent.id)}`
  const capabilities = useCapabilities(needed ? `${projectPath}/capabilities${agentQuery}` : null)
  const savedPrompts = useApi<SavedPrompt[]>(panel === 'add' ? '/api/prompts' : null)
  const models = capabilities.data?.models
  const modeChoices = capabilities.data?.modes ?? agent.features.modes?.choices ?? []

  const beforeCaret = text.slice(0, caret)
  const slashQuery = /^\/(\S*)$/.exec(beforeCaret)?.[1] ?? null
  const mentionQuery = slashQuery === null && offers(agent, 'fileMentions') ? (/(?:^|\s)@(\S*)$/.exec(beforeCaret)?.[1] ?? null) : null
  const files = useApi<string[]>(mentionQuery === null ? null : `${projectPath}/files?q=${encodeURIComponent(mentionQuery)}`)
  // The phone's own commands open a picker, so each needs the feature it picks from.
  const usableLocalCommands = localCommands.filter(
    (command) =>
      (command.name !== 'model' || offers(agent, 'models') || offers(agent, 'effort')) &&
      (command.name !== 'mode' || offers(agent, 'modes')),
  )
  const commands = slashQuery === null ? [] : matchCommands([...usableLocalCommands, ...(capabilities.data?.commands ?? [])], slashQuery)

  const changeText = (value: string, caretAt = value.length) => {
    setText(value)
    setCaret(caretAt)
    if (value.startsWith('/')) setCapabilitiesWanted(true)
    if (value) localStorage.setItem(draftKey, value)
    else localStorage.removeItem(draftKey)
  }

  const dictation = useDictation({
    engine: voiceEngine,
    speechVersion: speech.data?.version,
    onReplace: (spoken) => changeText(joinSpoken(typedBeforeDictation.current, spoken)),
    onLevel: (level) => {
      micButton.current?.style.setProperty('--mic-level', level.toFixed(3))
    },
  })

  useEffect(() => {
    if (voiceEngine === 'whistle' && speech.data?.version) {
      void preloadWhistleIfCached(speech.data.version)
    }
  }, [voiceEngine, speech.data?.version])

  useLayoutEffect(() => {
    fitHeight(input.current)
    if (pendingCaret.current !== null && input.current) {
      input.current.focus()
      input.current.setSelectionRange(pendingCaret.current, pendingCaret.current)
      pendingCaret.current = null
    }
  }, [text])

  const replaceBeforeCaret = (length: number, insert: string) => {
    const start = caret - length
    const value = text.slice(0, start) + insert + text.slice(caret)
    pendingCaret.current = start + insert.length
    changeText(value, start + insert.length)
  }

  const openSettings = () => {
    setCapabilitiesWanted(true)
    setModelQuery('')
    setModelsExpanded(false)
    setPanel('settings')
  }

  const chooseCommand = (command: SlashCommand) => {
    if (command.name === 'clear') {
      changeText('')
      onNewChat()
    } else if (command.name === 'model' || command.name === 'mode') {
      changeText('')
      openSettings()
    } else {
      replaceBeforeCaret(caret, `/${command.name} `)
    }
  }

  const chooseFile = (path: string) => {
    const mention = /\s/.test(path) ? `@"${path}" ` : `@${path} `
    replaceBeforeCaret((mentionQuery ?? '').length + 1, mention)
  }

  const insertPrompt = (body: string) => {
    if (text === '') {
      pendingCaret.current = body.length
      changeText(body, body.length)
      return
    }
    const needsSeparator = caret > 0 && !/\s/.test(text[caret - 1])
    replaceBeforeCaret(0, needsSeparator ? `\n${body}` : body)
  }

  const typeTrigger = (character: '@' | '/') => {
    if (character === '/') {
      pendingCaret.current = 1
      changeText(`/${text}`, 1)
      return
    }
    const needsSpace = caret > 0 && !/\s/.test(text[caret - 1])
    replaceBeforeCaret(0, needsSpace ? ' @' : '@')
  }

  const addImages = async (picked: File[]) => {
    if (!offers(agent, 'images')) return
    const room = imageLimit - images.length
    const pictures = picked.filter((file) => file.type.startsWith('image/'))
    if (pictures.length > room) setState({ kind: 'failed', message: `At most ${imageLimit} pictures per message.` })
    try {
      const prepared = await Promise.all(pictures.slice(0, room).map(prepareImage))
      setImages((current) => [...current, ...prepared].slice(0, imageLimit))
    } catch (caught) {
      setState({ kind: 'failed', message: errorMessage(caught) })
    }
  }

  const removeImage = (index: number) => {
    URL.revokeObjectURL(images[index].previewUrl)
    setImages((current) => current.filter((_, each) => each !== index))
  }

  const onPaste = (event: ClipboardEvent<HTMLTextAreaElement>) => {
    const pasted = Array.from(event.clipboardData.files).filter((file) => file.type.startsWith('image/'))
    if (pasted.length === 0) return
    event.preventDefault()
    addImages(pasted)
  }

  const hasContent = text.trim() !== '' || images.length > 0
  const canSend = hasContent && state.kind !== 'sending' && !blocked

  const send = async () => {
    if (!canSend) return
    dictation.cancel()
    setState({ kind: 'sending' })
    try {
      await submit({ text, images: images.map(({ mediaType, data }) => ({ mediaType, data })) })
      images.forEach((image) => URL.revokeObjectURL(image.previewUrl))
      setImages([])
      changeText('')
      setState({ kind: 'ready' })
      if (touchKeyboard) input.current?.blur()
    } catch (caught) {
      setState({ kind: 'failed', message: errorMessage(caught) })
    }
  }

  const changeSettings = (change: Partial<RunSettings>) => {
    onSettingsChange({ ...settings, ...change }).catch((caught: unknown) => setState({ kind: 'failed', message: errorMessage(caught) }))
  }

  const isDictating = dictation.state.kind === 'loading' || dictation.state.kind === 'listening'
  const isTranscribing = dictation.state.kind === 'transcribing'

  const toggleDictation = () => {
    if (!isDictating) typedBeforeDictation.current = text
    dictation.toggle()
  }

  const busy = status === 'working' || status === 'needs_you'
  const model = selectedModel(models, settings.model)
  const efforts = agent.protocol === 'command' ? effortChoices.map((choice) => choice.id) : (model?.supportedEffortLevels ?? [])
  const availableModes = offeredModes(modeChoices, model, settings.mode)
  const activeModeId = settings.mode || (availableModes[0]?.id ?? '')
  const activeModeChoice = availableModes.find((choice) => choice.id === activeModeId)
  const contextPercent = context && context.window > 0 ? Math.min(100, Math.round((context.used / context.window) * 100)) : undefined
  const suggestionsOpen = slashQuery !== null || mentionQuery !== null

  const summaryParts: string[] = []
  if (offers(agent, 'models')) summaryParts.push(modelLabel(settings, models, activeModel))
  if (offers(agent, 'effort') && settings.effort) summaryParts.push(effortLabel(settings.effort, effortChoices))
  if (offers(agent, 'modes')) summaryParts.push(modeLabel(settings.mode, modeChoices))
  const hasSettingsChip = showSettingsRow && summaryParts.length > 0

  const filteredModels = (models ?? []).filter((option) => {
    const query = modelQuery.trim().toLowerCase()
    if (!query) return true
    return (
      option.displayName.toLowerCase().includes(query) ||
      option.description.toLowerCase().includes(query) ||
      option.value.toLowerCase().includes(query)
    )
  })
  const visibleModels = (() => {
    if (modelsExpanded || modelQuery.trim() !== '' || filteredModels.length <= collapsedModelCount) {
      return filteredModels
    }
    const top = filteredModels.slice(0, collapsedModelCount)
    if (model && !top.includes(model)) {
      return [model, ...filteredModels.filter((option) => option !== model).slice(0, collapsedModelCount - 1)]
    }
    return top
  })()
  const hiddenModelCount = filteredModels.length - visibleModels.length

  const pickFirstSuggestion = () => {
    if (slashQuery !== null && commands[0]) chooseCommand(commands[0])
    else if (mentionQuery !== null && files.data?.[0]) chooseFile(files.data[0])
    else return false
    return true
  }

  const showMicAction = isDictating || isTranscribing || voiceEngine !== null
  const showStopAction = !isDictating && !isTranscribing && !hasContent && busy && Boolean(stop)

  const inputPlaceholder =
    state.kind === 'sending'
      ? 'Sending…'
      : dictation.state.kind === 'loading'
        ? 'Loading voice model…'
        : dictation.state.kind === 'listening'
          ? dictation.state.processing
            ? 'Listening… (processing)'
            : 'Listening…'
          : isTranscribing
            ? 'Transcribing…'
            : (placeholder ?? `Message ${agentName(agent)}…`)

  return (
    <div className="composer">
      {notes.map((note) => (
        <p key={note.text} className={`composer-note composer-${note.kind}`}>
          {note.text}
        </p>
      ))}
      {state.kind === 'failed' && <p className="composer-note composer-error">{state.message}</p>}
      {dictation.state.kind === 'failed' && <p className="composer-note composer-error">{dictation.state.message}</p>}

      {suggestionsOpen && (
        <div className="suggestions" role="listbox" aria-label={slashQuery !== null ? 'Commands' : 'Files'}>
          {slashQuery !== null && capabilities.loading && commands.length <= usableLocalCommands.length && (
            <p className="suggestion-note">Loading commands…</p>
          )}
          {slashQuery !== null && capabilities.error && <p className="suggestion-note">{capabilities.error.message}</p>}
          {commands.map((command) => (
            <button
              type="button"
              role="option"
              key={command.name}
              className="suggestion"
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => chooseCommand(command)}
            >
              <span className="suggestion-name">
                /{command.name}
                {command.argumentHint && <span className="suggestion-argument"> {command.argumentHint}</span>}
              </span>
              {command.description && <span className="suggestion-description">{command.description}</span>}
            </button>
          ))}
          {mentionQuery !== null && files.loading && !files.data && <p className="suggestion-note">Searching files…</p>}
          {mentionQuery !== null && files.error && <p className="suggestion-note">{files.error.message}</p>}
          {mentionQuery !== null && files.data?.length === 0 && <p className="suggestion-note">No matching files</p>}
          {files.data?.map((path) => (
            <button
              type="button"
              role="option"
              key={path}
              className="suggestion"
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => chooseFile(path)}
            >
              <span className="suggestion-name">{path.slice(path.lastIndexOf('/') + 1)}</span>
              <span className="suggestion-description">{path}</span>
            </button>
          ))}
          {slashQuery !== null && commands.length > 0 && (
            <div className="suggestion-footer">
              {commands.length} {commands.length === 1 ? 'command' : 'commands'} · keep typing to filter
            </div>
          )}
          {mentionQuery !== null && files.data && files.data.length > 0 && (
            <div className="suggestion-footer">
              {files.data.length} {files.data.length === 1 ? 'file' : 'files'} · keep typing to filter
            </div>
          )}
        </div>
      )}

      {images.length > 0 && (
        <div className="composer-images">
          {images.map((image, index) => (
            <div className="composer-image" key={image.previewUrl}>
              <img src={image.previewUrl} alt={`Picture ${index + 1}`} />
              <button type="button" className="composer-image-remove" onClick={() => removeImage(index)} aria-label="Remove picture">
                ×
              </button>
            </div>
          ))}
        </div>
      )}

      {(hasSettingsChip || (showSettingsRow && contextPercent !== undefined)) && (
        <div className="composer-meta-row">
          {hasSettingsChip ? (
            <button type="button" className="composer-settings-chip" onClick={openSettings}>
              <Sparkles size={13} strokeWidth={1.9} aria-hidden="true" />
              <span className="truncate">{summaryParts.join(' · ')}</span>
              <ChevronDown size={13} strokeWidth={2} aria-hidden="true" />
            </button>
          ) : (
            <span />
          )}
          {contextPercent !== undefined && context && (
            <div
              className="composer-context-inline"
              title={`${context.used.toLocaleString()} of ${context.window.toLocaleString()} tokens used`}
            >
              <div className="context-bar-track">
                <div
                  className={`context-bar-fill${contextPercent >= 80 ? ' context-bar-high' : ''}`}
                  style={{ width: `${contextPercent}%` }}
                />
              </div>
              <span className={contextPercent >= 80 ? 'context-high' : undefined}>{contextPercent}%</span>
            </div>
          )}
        </div>
      )}

      <div className="composer-input-row">
        <div className="composer-box">
          <textarea
            ref={input}
            className="composer-input"
            rows={1}
            placeholder={inputPlaceholder}
            value={text}
            onChange={(event) => {
              // Typing ends dictation: the engine would otherwise repeat words it had not confirmed yet.
              if (dictation.state.kind !== 'idle' && dictation.state.kind !== 'failed') dictation.cancel()
              changeText(event.target.value, event.target.selectionStart)
            }}
            onSelect={(event) => setCaret(event.currentTarget.selectionStart)}
            onPaste={onPaste}
            onKeyDown={(event) => {
              if (event.nativeEvent.isComposing) return
              if ((event.key === 'Tab' || (event.key === 'Enter' && !touchKeyboard)) && suggestionsOpen && pickFirstSuggestion()) {
                event.preventDefault()
              } else if (event.key === 'Enter' && !event.shiftKey && !touchKeyboard) {
                event.preventDefault()
                send()
              }
            }}
            enterKeyHint={touchKeyboard ? 'enter' : 'send'}
          />
          <div className="composer-box-actions">
        <button
          type="button"
          className="tool-button composer-plus-btn"
          onClick={() => setPanel('add')}
          aria-label="Add to message"
          title="Add to message"
        >
          <Plus size={22} strokeWidth={1.85} aria-hidden="true" />
        </button>
            <span className="composer-box-spacer" />
        {showMicAction && (
          <button
            ref={micButton}
            type="button"
            className={`composer-action-btn composer-mic-btn${isDictating ? ' tool-listening' : ''}${dictation.state.kind === 'listening' ? ' tool-mic-listening' : ''}`}
            onClick={toggleDictation}
            disabled={isTranscribing}
            aria-label={isDictating ? 'Stop dictation' : isTranscribing ? 'Transcribing' : 'Dictate'}
            aria-pressed={isDictating}
            title={isTranscribing ? 'Transcribing…' : 'Dictate'}
          >
            <Mic size={20} strokeWidth={1.85} aria-hidden="true" />
          </button>
        )}
        {showStopAction ? (
          <button
            type="button"
            className="composer-action-btn composer-stop-btn"
            onClick={() => stop?.()}
            aria-label="Stop agent"
            title="Stop agent"
          >
            <Square size={15} strokeWidth={2.1} aria-hidden="true" />
          </button>
        ) : (
          <button
            type="button"
            className="composer-action-btn composer-send-btn"
            onClick={send}
            disabled={!canSend}
            aria-label={busy ? 'Queue message' : 'Send'}
            title={busy ? 'Queue message' : 'Send'}
          >
            <ArrowUp size={20} strokeWidth={2.2} aria-hidden="true" />
          </button>
        )}
          </div>
        </div>
        <input
          ref={fileInput}
          type="file"
          accept="image/*"
          multiple
          hidden
          onChange={(event) => {
            addImages(Array.from(event.target.files ?? []))
            event.target.value = ''
          }}
        />
      </div>

      {panel === 'add' && (
        <Sheet title="Add to message" onClose={() => setPanel('none')}>
          <div className="add-sheet-grid">
            <button
              type="button"
              className="add-sheet-tile"
              disabled={!offers(agent, 'images')}
              onClick={() => {
                setPanel('none')
                fileInput.current?.click()
              }}
            >
              <span className="add-sheet-icon">
                <ImageIcon size={22} strokeWidth={1.8} aria-hidden="true" />
              </span>
              <span className="add-sheet-label">Photo</span>
            </button>
            <button
              type="button"
              className="add-sheet-tile"
              disabled={!offers(agent, 'fileMentions')}
              onClick={() => {
                setPanel('none')
                typeTrigger('@')
              }}
            >
              <span className="add-sheet-icon">
                <AtSign size={22} strokeWidth={1.8} aria-hidden="true" />
              </span>
              <span className="add-sheet-label">File</span>
            </button>
            <button
              type="button"
              className="add-sheet-tile"
              onClick={() => {
                setPanel('none')
                typeTrigger('/')
              }}
            >
              <span className="add-sheet-icon">
                <Command size={22} strokeWidth={1.8} aria-hidden="true" />
              </span>
              <span className="add-sheet-label">Command</span>
            </button>
            <button
              type="button"
              className="add-sheet-tile"
              onClick={() => setPanel('prompts')}
            >
              <span className="add-sheet-icon">
                <Bookmark size={22} strokeWidth={1.8} aria-hidden="true" />
              </span>
              <span className="add-sheet-label">Saved</span>
            </button>
          </div>

          <div className="section-label sheet-section-label">Saved prompts</div>
          <div className="ui-group sheet-group">
            {savedPrompts.loading && !savedPrompts.data && (
              <div className="ui-row ui-row-flush">
                <span className="ui-row-sub">Loading saved prompts…</span>
              </div>
            )}
            {savedPrompts.error && (
              <div className="ui-row ui-row-flush">
                <span className="ui-row-sub form-error">{savedPrompts.error.message}</span>
              </div>
            )}
            {savedPrompts.data?.map((prompt) => (
              <button
                key={prompt.id}
                type="button"
                className="ui-row ui-row-flush ui-row-no-icon"
                onClick={() => {
                  insertPrompt(prompt.body)
                  setPanel('none')
                }}
              >
                <div className="ui-row-main">
                  <div className="ui-row-title">{prompt.title}</div>
                  <div className="ui-row-sub">{prompt.body}</div>
                </div>
              </button>
            ))}
            <button
              type="button"
              className="ui-row ui-row-flush add-sheet-new-prompt"
              onClick={() => setPanel('new_prompt')}
            >
              <Plus size={18} strokeWidth={2} aria-hidden="true" />
              <span>New prompt</span>
            </button>
          </div>
        </Sheet>
      )}

      {(panel === 'prompts' || panel === 'new_prompt') && (
        <PromptsSheet
          draft={text}
          initialCreate={panel === 'new_prompt'}
          onInsert={insertPrompt}
          onClose={() => setPanel('none')}
        />
      )}

      {panel === 'settings' && (
        <Sheet
          title="Chat settings"
          onClose={() => setPanel('none')}
          tall
          footer={
            <button type="button" className="btn btn-primary btn-block" onClick={() => setPanel('none')}>
              Done
            </button>
          }
        >
          {offers(agent, 'models') && (
            <div className="settings-sheet-section">
              <div className="section-label sheet-section-label">Model</div>
              {(modelsExpanded || modelQuery !== '') && models && models.length > collapsedModelCount && (
                <div className="sheet-search settings-sheet-search">
                  <Search size={16} strokeWidth={1.8} aria-hidden="true" />
                  <input
                    type="search"
                    className="sheet-search-input"
                    value={modelQuery}
                    onChange={(event) => setModelQuery(event.target.value)}
                    placeholder={`Search ${models.length} models`}
                    aria-label="Search models"
                  />
                </div>
              )}
              {capabilities.loading && !models && <p className="sheet-note">Loading models…</p>}
              {capabilities.error && <p className="sheet-note form-error">{capabilities.error.message}</p>}
              {models && models.length > 0 && (
                <div className="ui-group sheet-group">
                  {visibleModels.map((option) => {
                    const isSelected = option === model
                    return (
                      <button
                        key={option.value}
                        type="button"
                        className="ui-row ui-row-flush ui-row-no-icon settings-model-row"
                        onClick={() => {
                          const keepsEffort = option.supportedEffortLevels?.includes(settings.effort) ?? false
                          changeSettings({ model: modelValue(option), effort: keepsEffort ? settings.effort : '' })
                        }}
                      >
                        <div className="ui-row-main">
                          <div className="ui-row-title">{option.displayName}</div>
                          {option.description && <div className="ui-row-sub">{option.description}</div>}
                        </div>
                        {isSelected && <Check size={18} strokeWidth={2.4} className="settings-model-check" aria-hidden="true" />}
                      </button>
                    )
                  })}
                  {modelQuery.trim() === '' && filteredModels.length > collapsedModelCount && (
                    <button
                      type="button"
                      className="ui-row ui-row-flush ui-row-no-icon settings-model-more"
                      onClick={() => setModelsExpanded((expanded) => !expanded)}
                    >
                      <span className="ui-row-main">
                        <span className="ui-row-sub">
                          {modelsExpanded ? 'Show fewer' : `Show ${hiddenModelCount} more`}
                        </span>
                      </span>
                      {modelsExpanded ? (
                        <ChevronUp size={16} strokeWidth={2} className="ui-row-chevron" aria-hidden="true" />
                      ) : (
                        <ChevronDown size={16} strokeWidth={2} className="ui-row-chevron" aria-hidden="true" />
                      )}
                    </button>
                  )}
                </div>
              )}
            </div>
          )}

          {offers(agent, 'effort') && efforts.length > 0 && (
            <div className="settings-sheet-section">
              <div className="section-label sheet-section-label">Effort</div>
              <div className="sheet-segmented-wrap">
                <div className="segmented" role="group" aria-label="Effort">
                  {efforts.map((effort) => {
                    const active = settings.effort === effort
                    return (
                      <button
                        type="button"
                        key={effort}
                        aria-pressed={active}
                        className={`segmented-item${active ? ' is-active' : ''}`}
                        onClick={() => changeSettings({ effort: active ? '' : effort })}
                      >
                        {effortLabel(effort, effortChoices)}
                      </button>
                    )
                  })}
                </div>
                {settings.effort === '' && <p className="settings-sheet-hint">Using agent default effort.</p>}
              </div>
            </div>
          )}

          {offers(agent, 'modes') && availableModes.length > 0 && (
            <div className="settings-sheet-section">
              <div className="section-label sheet-section-label">Permission mode</div>
              <div className="sheet-segmented-wrap">
                <div className="segmented" role="group" aria-label="Permission mode">
                  {availableModes.map((mode) => {
                    const active = activeModeId === mode.id
                    return (
                      <button
                        type="button"
                        key={mode.id}
                        aria-pressed={active}
                        className={`segmented-item settings-mode-item${active ? ' is-active' : ''}`}
                        onClick={() => changeSettings({ mode: mode.id })}
                      >
                        {mode.label}
                      </button>
                    )
                  })}
                </div>
                {activeModeChoice?.description && (
                  <p className="settings-sheet-hint">{activeModeChoice.description}</p>
                )}
                <p className="settings-sheet-hint">Turning permission checks off is only possible on the Mac.</p>
              </div>
            </div>
          )}
        </Sheet>
      )}
    </div>
  )
}
