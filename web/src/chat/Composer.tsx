import { ArrowUp, Bookmark, ChevronDown, Clock, Mic, Paperclip, Search, Shield, Sparkles } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState, type ClipboardEvent } from 'react'
import { errorMessage, useApi } from '../api'
import type { Capabilities, OutgoingMessage, RunSettings, SessionStatus, SlashCommand } from '../types'
import { preloadWhistleIfCached, resolveVoiceEngine, useDictation, type SpeechStatus } from '../voice'
import { maxImages, prepareImage, type PendingImage } from './images'
import './micRing.css'
import PromptsSheet from './PromptsSheet'
import { effortLabel, modeLabel, modelLabel, modelValue, offeredModes, selectedModel } from './runSettings'
import Sheet, { SheetOption } from './Sheet'
import { agentName, offers, useAgent } from './useAgent'

type SendState = { kind: 'ready' } | { kind: 'sending' } | { kind: 'failed'; message: string }
type Panel = 'none' | 'mode' | 'model' | 'prompts'

export type ComposerNote = { kind: 'warning' | 'error'; text: string }

type Props = {
  projectId: string
  // agentId is who runs this chat; unset means the default agent.
  agentId?: string
  draftKey: string
  settings: RunSettings
  activeModel?: string
  context?: { used: number; window: number }
  status: SessionStatus | undefined
  notes: ComposerNote[]
  // blocked stops sending, e.g. while VS Code works on the same chat.
  blocked: boolean
  queueCount?: number
  onQueueClick?: () => void
  onCompact?: () => void
  onSettingsChange: (settings: RunSettings) => Promise<unknown>
  submit: (message: OutgoingMessage) => Promise<unknown>
  // stop is given while Tether's Claude is working on this chat.
  stop?: () => Promise<unknown>
  onNewChat: () => void
}

// Commands the phone answers itself instead of sending them to Claude.
const localCommands: SlashCommand[] = [
  { name: 'model', description: 'Choose the model and effort', argumentHint: '' },
  { name: 'mode', description: 'Choose how Claude asks for permission', argumentHint: '' },
  { name: 'clear', description: 'Start a new chat', argumentHint: '' },
]

// On a touch keyboard Enter makes a new line and the button sends; with a real keyboard Enter sends.
const touchKeyboard = matchMedia('(pointer: coarse)').matches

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
  const { projectId, agentId, draftKey, settings, activeModel, context, status, notes, blocked, queueCount, onQueueClick, onCompact, onSettingsChange, submit, onNewChat } = props
  const projectPath = `/api/projects/${encodeURIComponent(projectId)}`
  const [text, setText] = useState(() => localStorage.getItem(draftKey) ?? '')
  const [caret, setCaret] = useState(() => text.length)
  const [images, setImages] = useState<PendingImage[]>([])
  const [state, setState] = useState<SendState>({ kind: 'ready' })
  const [panel, setPanel] = useState<Panel>('none')
  const [modelQuery, setModelQuery] = useState('')
  const [capabilitiesWanted, setCapabilitiesWanted] = useState(false)
  const input = useRef<HTMLTextAreaElement>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const micButton = useRef<HTMLButtonElement>(null)
  const pendingCaret = useRef<number | null>(null)
  const typedBeforeDictation = useRef('')

  const agent = useAgent(agentId)
  const effortChoices = agent?.features.effort?.choices ?? []
  const imageLimit = agent?.features.images?.maxCount || maxImages
  const speech = useApi<SpeechStatus>('/api/speech')
  // Until the Mac says whether Whistle is there, a tap must not silently fall back to the browser engine.
  const voiceEngine = speech.loading && !speech.data ? null : resolveVoiceEngine(speech.data)
  // An agent that reports its own modes has to be asked before the mode in use can be named.
  const needed = capabilitiesWanted || agent?.features.modes?.from === 'agent'
  const agentQuery = agentId ? `?agent=${encodeURIComponent(agentId)}` : ''
  const capabilities = useApi<Capabilities>(needed ? `${projectPath}/capabilities${agentQuery}` : null)
  const models = capabilities.data?.models
  const modeChoices = capabilities.data?.modes ?? agent?.features.modes?.choices ?? []

  const beforeCaret = text.slice(0, caret)
  const slashQuery = /^\/(\S*)$/.exec(beforeCaret)?.[1] ?? null
  const mentionQuery = slashQuery === null && offers(agent, 'fileMentions') ? (/(?:^|\s)@(\S*)$/.exec(beforeCaret)?.[1] ?? null) : null
  const files = useApi<string[]>(mentionQuery === null ? null : `${projectPath}/files?q=${encodeURIComponent(mentionQuery)}`)
  // The phone's own commands open a picker, so each needs the feature it picks from.
  const usableLocalCommands = localCommands.filter(
    (command) => (command.name !== 'model' || offers(agent, 'models')) && (command.name !== 'mode' || offers(agent, 'modes')),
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

  const openPanel = (next: Panel) => {
    setCapabilitiesWanted(true)
    if (next === 'model') setModelQuery('')
    setPanel(next)
  }

  const chooseCommand = (command: SlashCommand) => {
    if (command.name === 'clear') {
      changeText('')
      onNewChat()
    } else if (command.name === 'model' || command.name === 'mode') {
      changeText('')
      openPanel(command.name)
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

  // The @ and / buttons type the character, so the same suggestions open as when typing it.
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
      // Hiding the keyboard shows the reply coming in.
      if (touchKeyboard) input.current?.blur()
    } catch (caught) {
      setState({ kind: 'failed', message: errorMessage(caught) })
    }
  }

  const changeSettings = (change: Partial<RunSettings>) => {
    onSettingsChange({ ...settings, ...change }).catch((caught: unknown) => setState({ kind: 'failed', message: errorMessage(caught) }))
  }

  const isDictating = dictation.state.kind === 'loading' || dictation.state.kind === 'listening'

  const toggleDictation = () => {
    if (!isDictating) typedBeforeDictation.current = text
    dictation.toggle()
  }

  const busy = status === 'working' || status === 'needs_you'
  const model = selectedModel(models, settings.model)
  const efforts = agent?.protocol === 'command' ? effortChoices.map((choice) => choice.id) : (model?.supportedEffortLevels ?? [])
  const contextPercent = context && context.window > 0 ? Math.min(100, Math.round((context.used / context.window) * 100)) : undefined
  const suggestionsOpen = slashQuery !== null || mentionQuery !== null

  const pickFirstSuggestion = () => {
    if (slashQuery !== null && commands[0]) chooseCommand(commands[0])
    else if (mentionQuery !== null && files.data?.[0]) chooseFile(files.data[0])
    else return false
    return true
  }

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

      <div className="composer-chips">
        {offers(agent, 'models') && (
          <button type="button" className="composer-chip" onClick={() => openPanel('model')}>
            <Sparkles size={16} strokeWidth={1.8} aria-hidden="true" />
            <span>{modelLabel(settings, models, activeModel)}</span>
            <ChevronDown size={14} strokeWidth={1.8} aria-hidden="true" />
          </button>
        )}
        {offers(agent, 'effort') && (
          <button type="button" className="composer-chip" onClick={() => openPanel('model')}>
            <span>{settings.effort ? `${effortLabel(settings.effort, effortChoices)} effort` : 'Default effort'}</span>
          </button>
        )}
        {offers(agent, 'modes') && (
          <button type="button" className={`composer-chip meta-mode-${settings.mode || 'unset'}`} onClick={() => openPanel('mode')}>
            <Shield size={16} strokeWidth={1.8} aria-hidden="true" />
            <span>{modeLabel(settings.mode, modeChoices)}</span>
          </button>
        )}
        {queueCount !== undefined && queueCount > 0 && (
          <button type="button" className="composer-chip" onClick={onQueueClick}>
            <Clock size={16} strokeWidth={1.8} aria-hidden="true" />
            <span>Queue {queueCount}</span>
          </button>
        )}
        <div className="composer-pill-tools">
          {offers(agent, 'fileMentions') && (
            <button type="button" className="pill-tool-button pill-tool-text" onClick={() => typeTrigger('@')} aria-label="Mention a file" title="Mention a file">
              @
            </button>
          )}
          <button type="button" className="pill-tool-button pill-tool-text" onClick={() => typeTrigger('/')} aria-label="Commands" title="Commands">
            /
          </button>
          <button type="button" className="pill-tool-button" onClick={() => setPanel('prompts')} aria-label="Saved prompts" title="Saved prompts">
            <Bookmark size={16} strokeWidth={1.8} aria-hidden="true" />
          </button>
        </div>
      </div>

      {contextPercent !== undefined && context && (
        <div className="composer-context" title={`${context.used.toLocaleString()} of ${context.window.toLocaleString()} tokens`}>
          <div className="context-bar-track">
            <div className={`context-bar-fill${contextPercent >= 80 ? ' context-bar-high' : ''}`} style={{ width: `${contextPercent}%` }} />
          </div>
          <span className={contextPercent >= 80 ? 'context-high' : undefined}>{contextPercent}% context</span>
          {onCompact && (
            <button type="button" className="context-compact-button" onClick={onCompact} disabled={blocked}>
              Compact
            </button>
          )}
        </div>
      )}

      <div className="composer-input-row">
        {offers(agent, 'images') && (
          <button type="button" className="tool-button" onClick={() => fileInput.current?.click()} aria-label="Attach image" title="Attach image">
            <Paperclip size={22} strokeWidth={1.8} aria-hidden="true" />
          </button>
        )}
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
        <div className="composer-input-pill">
          <textarea
            ref={input}
            className="composer-input"
            rows={1}
            placeholder={
              state.kind === 'sending'
                ? 'Sending…'
                : dictation.state.kind === 'loading'
                  ? 'Loading voice model…'
                  : dictation.state.kind === 'listening'
                    ? dictation.state.processing
                      ? 'Listening… (processing)'
                      : 'Listening…'
                    : dictation.state.kind === 'transcribing'
                      ? 'Transcribing…'
                      : `Message ${agentName(agent)}…`
            }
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
          {voiceEngine !== null && (
            <button
              ref={micButton}
              type="button"
              className={`pill-tool-button${isDictating ? ' tool-listening' : ''}${dictation.state.kind === 'listening' ? ' tool-mic-listening' : ''}`}
              onClick={toggleDictation}
              disabled={dictation.state.kind === 'transcribing'}
              aria-label={
                isDictating
                  ? 'Stop dictation'
                  : dictation.state.kind === 'transcribing'
                    ? 'Transcribing'
                    : 'Dictate'
              }
              aria-pressed={isDictating}
              title={dictation.state.kind === 'transcribing' ? 'Transcribing…' : 'Dictate'}
            >
              <Mic size={18} strokeWidth={1.8} aria-hidden="true" />
            </button>
          )}
        </div>
        <button type="button" className="composer-button" onClick={send} disabled={!canSend} aria-label={busy ? 'Queue message' : 'Send'} title={busy ? 'Queue message' : 'Send'}>
          <ArrowUp size={22} strokeWidth={1.8} aria-hidden="true" />
        </button>
      </div>

      {panel === 'prompts' && <PromptsSheet draft={text} onInsert={insertPrompt} onClose={() => setPanel('none')} />}

      {panel === 'mode' && (
        <Sheet title="Permission mode" onClose={() => setPanel('none')}>
          {offeredModes(modeChoices, model, settings.mode).map((mode) => (
            <SheetOption
              key={mode.id}
              label={mode.label}
              description={mode.description}
              selected={settings.mode === mode.id}
              onClick={() => {
                changeSettings({ mode: mode.id })
                setPanel('none')
              }}
            />
          ))}
          <p className="sheet-note">Turning permission checks off is only possible on the Mac.</p>
        </Sheet>
      )}

      {panel === 'model' && (
        <Sheet
          title="Switch model for this chat"
          onClose={() => setPanel('none')}
          tall
          footer={
            models && models.length > 0 ? (
              <>
                {models.length} models on your plan
                <br />
                The new model applies from your next message
              </>
            ) : undefined
          }
        >
          <div className="sheet-search">
            <Search size={18} strokeWidth={1.8} aria-hidden="true" />
            <input
              type="search"
              className="sheet-search-input"
              value={modelQuery}
              onChange={(event) => setModelQuery(event.target.value)}
              placeholder={models ? `Search ${models.length} models` : 'Search models'}
              aria-label="Search models"
            />
          </div>
          {capabilities.loading && !models && <p className="sheet-note">Loading models…</p>}
          {capabilities.error && <p className="sheet-note form-error">{capabilities.error.message}</p>}
          {models
            ?.filter((option) => {
              const q = modelQuery.trim().toLowerCase()
              if (!q) return true
              return option.displayName.toLowerCase().includes(q) || option.description.toLowerCase().includes(q) || option.value.toLowerCase().includes(q)
            })
            .map((option) => (
              <SheetOption
                key={option.value}
                label={option.displayName}
                description={option.description}
                selected={option === model}
                onClick={() => {
                  const keepsEffort = option.supportedEffortLevels?.includes(settings.effort) ?? false
                  changeSettings({ model: modelValue(option), effort: keepsEffort ? settings.effort : '' })
                }}
              />
            ))}
          {efforts.length > 0 && (
            <>
              <h3 className="sheet-section">Effort</h3>
              <div className="effort-row">
                {['', ...efforts].map((effort) => (
                  <button
                    type="button"
                    key={effort || 'default'}
                    className={`effort-chip${settings.effort === effort ? ' effort-chip-selected' : ''}`}
                    onClick={() => changeSettings({ effort })}
                  >
                    {effort === '' ? 'Default' : effortLabel(effort, effortChoices)}
                  </button>
                ))}
              </div>
            </>
          )}
        </Sheet>
      )}
    </div>
  )
}
