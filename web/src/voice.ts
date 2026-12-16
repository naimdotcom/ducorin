import { useEffect, useRef, useState } from 'react'

// The parts of the Web Speech API Tether uses; TypeScript's DOM types don't include it.
type SpeechResult = { isFinal: boolean; 0: { transcript: string } }
type SpeechEvent = { results: ArrayLike<SpeechResult> }
type Recognition = {
  continuous: boolean
  interimResults: boolean
  lang: string
  onresult: ((event: SpeechEvent) => void) | null
  onerror: ((event: { error: string }) => void) | null
  onend: (() => void) | null
  start: () => void
  stop: () => void
}
type RecognitionConstructor = new () => Recognition

const speechWindow = window as unknown as { SpeechRecognition?: RecognitionConstructor; webkitSpeechRecognition?: RecognitionConstructor }
const SpeechRecognition = speechWindow.SpeechRecognition ?? speechWindow.webkitSpeechRecognition

// Chrome on Android has it (over HTTPS); Firefox and some iOS browsers don't, so the mic button hides there.
export const dictationSupported = SpeechRecognition !== undefined

export type DictationState = { kind: 'idle' } | { kind: 'listening' } | { kind: 'failed'; message: string }

const errorMessages: Record<string, string> = {
  'not-allowed': 'The browser is not allowed to use the microphone.',
  'service-not-allowed': 'The browser is not allowed to use the microphone.',
  network: 'Dictation needs a network connection.',
  'audio-capture': 'No microphone found.',
}

const wordChar = /[\p{L}\p{M}\p{N}_]/u

function isWordPrefix(segment: string, prefix: string): boolean {
  if (!prefix || !segment.startsWith(prefix)) return false
  return segment.length === prefix.length || !wordChar.test(segment[prefix.length])
}

// Collapse cumulative results (e.g. Android Chrome with continuous=true) while keeping separate segments.
function mergeResults(results: ArrayLike<SpeechResult>): string {
  const kept: string[] = []
  for (let i = 0; i < results.length; i++) {
    const segment = results[i][0].transcript
    if (!segment) continue
    const normalized = segment.trim().toLowerCase()
    const prevNormalized = kept.length > 0 ? kept[kept.length - 1].trim().toLowerCase() : ''
    if (isWordPrefix(normalized, prevNormalized)) {
      kept[kept.length - 1] = segment
    } else {
      kept.push(segment)
    }
  }
  return kept.join('')
}

// useDictation turns speech into text. onText gets everything said since start, interim words included,
// so the caller can show it as it comes.
export function useDictation(onText: (spoken: string) => void) {
  const [state, setState] = useState<DictationState>({ kind: 'idle' })
  const recognition = useRef<Recognition | null>(null)
  const onTextRef = useRef(onText)
  useEffect(() => {
    onTextRef.current = onText
  })
  useEffect(() => () => recognition.current?.stop(), [])

  const start = () => {
    if (!SpeechRecognition || recognition.current) return
    const listener = new SpeechRecognition()
    listener.continuous = true
    listener.interimResults = true
    listener.lang = navigator.language
    listener.onresult = (event) => {
      onTextRef.current(mergeResults(event.results))
    }
    listener.onerror = (event) => {
      if (event.error === 'no-speech' || event.error === 'aborted') return
      setState({ kind: 'failed', message: errorMessages[event.error] ?? `Dictation stopped: ${event.error}` })
    }
    listener.onend = () => {
      recognition.current = null
      setState((current) => (current.kind === 'listening' ? { kind: 'idle' } : current))
    }
    recognition.current = listener
    setState({ kind: 'listening' })
    listener.start()
  }

  const stop = () => recognition.current?.stop()

  return { state, toggle: state.kind === 'listening' ? stop : start, stop }
}
