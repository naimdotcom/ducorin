import { Bookmark } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState, type ClipboardEvent } from 'react'
import { errorMessage, useApi } from '../api'
import type { Capabilities, OutgoingMessage, RunSettings, SessionStatus, SlashCommand } from '../types'
import { preloadWhistleIfCached, resolveVoiceEngine, useDictation, type SpeechStatus } from '../voice'
import { maxImages, prepareImage, type PendingImage } from './images'
import './micRing.css'
import PromptsSheet from './PromptsSheet'
import { effortLabels, modeLabel, modelLabel, modelValue, modeOptions, selectedModel } from './runSettings'
import Sheet, { SheetOption } from './Sheet'

type SendState = { kind: 'ready' } | { kind: 'sending' } | { kind: 'failed'; message: string }
type Panel = 'none' | 'mode' | 'model' | 'prompts'

export type ComposerNote = { kind: 'warning' | 'error'; text: string }

type Props = {
  projectId: string
  draftKey: string
  settings: RunSettings
  activeModel?: string
  context?: { used: number; window: number }
  status: SessionStatus | undefined
  notes: ComposerNote[]
  // blocked stops sending, e.g. while VS Code works on the same chat.
  blocked: boolean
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
  const all = [...localCommands, ...commands].filter((command) => {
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
  const { projectId, draftKey, settings, activeModel, context, status, notes, blocked, onSettingsChange, submit, stop, onNewChat } = props
  const projectPath = `/api/projects/${encodeURIComponent(projectId)}`
  const [text, setText] = useState(() => localStorage.getItem(draftKey) ?? '')
  const [caret, setCaret] = useState(() => text.length)
  const [images, setImages] = useState<PendingImage[]>([])
  const [state, setState] = useState<SendState>({ kind: 'ready' })
  const [panel, setPanel] = useState<Panel>('none')
  const [capabilitiesWanted, setCapabilitiesWanted] = useState(false)
  const input = useRef<HTMLTextAreaElement>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const micButton = useRef<HTMLButtonElement>(null)
  const pendingCaret = useRef<number | null>(null)
  const typedBeforeDictation = useRef('')

  const speech = useApi<SpeechStatus>('/api/speech')
  // Until the Mac says whether Whistle is there, a tap must not silently fall back to the browser engine.
  const voiceEngine = speech.loading && !speech.data ? null : resolveVoiceEngine(speech.data)
  const capabilities = useApi<Capabilities>(capabilitiesWanted ? `${projectPath}/capabilities` : null)
  const models = capabilities.data?.models

  const beforeCaret = text.slice(0, caret)
  const slashQuery = /^\/(\S*)$/.exec(beforeCaret)?.[1] ?? null
  const mentionQuery = slashQuery === null ? (/(?:^|\s)@(\S*)$/.exec(beforeCaret)?.[1] ?? null) : null
  const files = useApi<string[]>(mentionQuery === null ? null : `${projectPath}/files?q=${encodeURIComponent(mentionQuery)}`)
  const commands = slashQuery === null ? [] : matchCommands(capabilities.data?.commands ?? [], slashQuery)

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
    const room = maxImages - images.length
    const pictures = picked.filter((file) => file.type.startsWith('image/'))
    if (pictures.length > room) setState({ kind: 'failed', message: `At most ${maxImages} pictures per message.` })
    try {
      const prepared = await Promise.all(pictures.slice(0, room).map(prepareImage))
      setImages((current) => [...current, ...prepared].slice(0, maxImages))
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

  const stopClaude = async () => {
    try {
      await stop?.()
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
  const efforts = model?.supportedEffortLevels ?? []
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
          {slashQuery !== null && capabilities.loading && commands.length <= localCommands.length && (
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

      <div className="composer-card">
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
        <textarea
          ref={input}
          className="composer-input"
          rows={1}
          placeholder={
            dictation.state.kind === 'loading'
              ? 'Loading voice model…'
              : dictation.state.kind === 'listening'
                ? dictation.state.processing
                  ? 'Listening… (processing)'
                  : 'Listening…'
                : dictation.state.kind === 'transcribing'
                  ? 'Transcribing…'
                  : 'Message Claude, / for commands, @ for files'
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
        <div className="composer-toolbar">
          <div className="composer-tools">
            <button type="button" className="tool-button" onClick={() => fileInput.current?.click()} aria-label="Attach pictures" title="Attach pictures">
              <svg viewBox="0 0 20 20" width="19" height="19" aria-hidden="true">
                <path
                  d="M13.5 6.5 7.6 12.4a1.6 1.6 0 0 0 2.3 2.3l6-6a3.2 3.2 0 0 0-4.6-4.6l-6 6a4.8 4.8 0 0 0 6.8 6.8l5.4-5.4"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.6"
                  strokeLinecap="round"
                />
              </svg>
            </button>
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
            <button type="button" className="tool-button tool-text" onClick={() => typeTrigger('@')} aria-label="Mention a file" title="Mention a file">
              @
            </button>
            <button type="button" className="tool-button tool-text" onClick={() => typeTrigger('/')} aria-label="Commands" title="Commands">
              /
            </button>
            <button type="button" className="tool-button" onClick={() => setPanel('prompts')} aria-label="Saved prompts" title="Saved prompts">
              <Bookmark size={18} strokeWidth={1.75} aria-hidden="true" />
            </button>
            {voiceEngine !== null && (
              <button
                ref={micButton}
                type="button"
                className={`tool-button${isDictating ? ' tool-listening' : ''}${dictation.state.kind === 'listening' ? ' tool-mic-listening' : ''}`}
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
                <svg viewBox="0 0 20 20" width="19" height="19" aria-hidden="true">
                  <rect x="7" y="2.5" width="6" height="10" rx="3" fill="none" stroke="currentColor" strokeWidth="1.6" />
                  <path d="M4.5 9.5a5.5 5.5 0 0 0 11 0M10 15v2.5" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
                </svg>
              </button>
            )}
          </div>
          <span className={`composer-status${busy || dictation.state.kind === 'transcribing' ? ' composer-status-busy' : ''}`}>
            {state.kind === 'sending'
              ? 'Sending…'
              : dictation.state.kind === 'transcribing'
                ? 'Transcribing…'
                : status === 'working'
                  ? 'Working…'
                  : status === 'needs_you'
                    ? 'Waiting for you'
                    : ''}
          </span>
          {stop && busy && !hasContent ? (
            <button type="button" className="composer-button composer-stop" onClick={stopClaude} aria-label="Stop" title="Stop">
              <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
                <rect x="3" y="3" width="10" height="10" rx="1.5" fill="currentColor" />
              </svg>
            </button>
          ) : (
            <button type="button" className="composer-button" onClick={send} disabled={!canSend} aria-label={busy ? 'Queue message' : 'Send'} title={busy ? 'Queue message' : 'Send'}>
              <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true">
                <path d="M8 13V3M3.5 7.5 8 3l4.5 4.5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
              </svg>
            </button>
          )}
        </div>
      </div>

      <div className="composer-meta">
        <button type="button" className={`meta-chip meta-mode-${settings.mode || 'unset'}`} onClick={() => openPanel('mode')}>
          {modeLabel(settings.mode)}
        </button>
        <button type="button" className="meta-chip" onClick={() => openPanel('model')}>
          {modelLabel(settings, models, activeModel)}
          {settings.effort && ` · ${effortLabels[settings.effort] ?? settings.effort}`}
        </button>
        {contextPercent !== undefined && context && (
          <span
            className={`context-meter${contextPercent >= 80 ? ' context-high' : ''}`}
            title={`${context.used.toLocaleString()} of ${context.window.toLocaleString()} tokens`}
          >
            {contextPercent}% context
          </span>
        )}
      </div>

      {panel === 'prompts' && <PromptsSheet draft={text} onInsert={insertPrompt} onClose={() => setPanel('none')} />}

      {panel === 'mode' && (
        <Sheet title="Permission mode" onClose={() => setPanel('none')}>
          {modeOptions
            .filter((option) => option.value !== 'auto' || (model?.supportsAutoMode ?? false) || settings.mode === 'auto')
            .map((option) => (
              <SheetOption
                key={option.value}
                label={option.label}
                description={option.description}
                selected={settings.mode === option.value}
                onClick={() => {
                  changeSettings({ mode: option.value })
                  setPanel('none')
                }}
              />
            ))}
          <p className="sheet-note">Turning permission checks off is only possible on the Mac.</p>
        </Sheet>
      )}

      {panel === 'model' && (
        <Sheet title="Switch model for this chat" onClose={() => setPanel('none')} tall>
          {capabilities.loading && !models && <p className="sheet-note">Loading models…</p>}
          {capabilities.error && <p className="sheet-note form-error">{capabilities.error.message}</p>}
          {models?.map((option) => (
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
                    {effort === '' ? 'Default' : (effortLabels[effort] ?? effort)}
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
