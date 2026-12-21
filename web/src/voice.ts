import { useEffect, useRef, useState } from 'react'

// The parts of the Web Speech API Ducorin uses; TypeScript's DOM types don't include it.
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

export const browserSpeechSupported = SpeechRecognition !== undefined
export const whistleSupported =
  typeof Worker !== 'undefined' &&
  typeof WebAssembly === 'object' &&
  typeof navigator !== 'undefined' &&
  Boolean(navigator.mediaDevices?.getUserMedia) &&
  typeof AudioContext !== 'undefined' &&
  typeof AudioWorkletNode !== 'undefined'

export type SpeechStatus = {
  installed: boolean
  version: string
  sizeBytes: number
}

export type VoiceEngineChoice = 'browser' | 'whistle'

export type DictationState =
  | { kind: 'idle' }
  | { kind: 'loading' }
  | { kind: 'listening'; processing?: boolean }
  | { kind: 'transcribing' }
  | { kind: 'failed'; message: string }

const voiceEngineStorageKey = 'ducorin.voiceEngine'
const speechCachePrefix = 'ducorin-speech-'
const speechFileNames = ['cactus.js', 'cactus.wasm', 'whistle.cact']
const maxRecordingMs = 5 * 60 * 1000
const noAudioTimeoutMs = 3000
const silenceTimeoutMs = 6000
const processingHintDelayMs = 3000
const muteTimeoutMs = 1500
const flushTimeoutMs = 500
// Noise suppression can push a quiet room very low, so only a truly dead input counts.
const digitalSilencePeak = 0.0001
const speechLevelThreshold = 0.01
const noSoundMessage = 'No sound is reaching the microphone. Check that no other app is using it.'
const whistleLanguages = new Set(['en', 'de', 'fr', 'es', 'it', 'nl', 'pl'])

export function getStoredVoiceEngine(): VoiceEngineChoice | null {
  const stored = localStorage.getItem(voiceEngineStorageKey)
  return stored === 'browser' || stored === 'whistle' ? stored : null
}

export function setStoredVoiceEngine(choice: VoiceEngineChoice): void {
  localStorage.setItem(voiceEngineStorageKey, choice)
}

export function resolveVoiceEngine(speech: SpeechStatus | undefined): VoiceEngineChoice | null {
  const whistleReady = Boolean(speech?.installed) && whistleSupported
  const stored = getStoredVoiceEngine()
  if (stored === 'browser' && browserSpeechSupported) return 'browser'
  if (stored === 'whistle' && whistleReady) return 'whistle'
  if (whistleReady) return 'whistle'
  if (browserSpeechSupported) return 'browser'
  return null
}

let persistRequested = false

export function requestPersistentStorage(): void {
  if (persistRequested) return
  persistRequested = true
  navigator.storage?.persist?.().catch(() => {})
}

function speechFileUrls(version: string): string[] {
  const base = `/api/speech/files/${encodeURIComponent(version)}`
  return speechFileNames.map((name) => `${base}/${name}`)
}

export async function isWhistleCached(version: string): Promise<boolean> {
  if (!version || typeof caches === 'undefined') return false
  try {
    const cache = await caches.open(`${speechCachePrefix}${version}`)
    const matches = await Promise.all(speechFileUrls(version).map((url) => cache.match(url)))
    return matches.every(Boolean)
  } catch {
    return false
  }
}

export function useWhistleCached(version: string | undefined, enabled: boolean) {
  const [cached, setCached] = useState<boolean | null>(null)

  useEffect(() => {
    if (!enabled || !version) return
    let cancelled = false
    void isWhistleCached(version).then((result) => {
      if (!cancelled) setCached(result)
    })
    return () => {
      cancelled = true
    }
  }, [version, enabled])

  return [enabled && version ? cached : null, setCached] as const
}

function whistleLanguage(): string {
  const primary = (navigator.language || 'en').split('-')[0].toLowerCase()
  return whistleLanguages.has(primary) ? primary : 'en'
}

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

function joinTranscript(committed: string[], pending: string): string {
  const parts = [...committed]
  const trimmedPending = pending.trim()
  if (trimmedPending) parts.push(trimmedPending)
  return parts.join(' ')
}

type PendingCacheJob = {
  resolve: (ok: boolean) => void
  reject: (error: Error) => void
}

type StreamListener = {
  onReady: () => void
  onProgress: (text: string, pending: string) => void
  onDone: (text: string) => void
  onError: (message: string) => void
}

type WorkerMessage = {
  type?: string
  id?: number
  streamId?: number
  version?: string
  ok?: boolean
  text?: string
  pending?: string
  message?: string
}

let worker: Worker | null = null
let initializedVersion: string | null = null
let nextJobId = 1
let nextStreamId = 1
const pendingCacheJobs = new Map<number, PendingCacheJob>()
const streamListeners = new Map<number, StreamListener>()

function resetWorker(message: string) {
  if (worker) {
    worker.terminate()
    worker = null
    initializedVersion = null
  }
  for (const job of pendingCacheJobs.values()) {
    job.reject(new Error(message))
  }
  pendingCacheJobs.clear()
  for (const listener of streamListeners.values()) {
    listener.onError(message)
  }
  streamListeners.clear()
}

function ensureWorker(): Worker {
  if (worker) return worker

  const instance = new Worker('/speech-worker.js')
  instance.onmessage = (event: MessageEvent) => {
    const data = event.data as WorkerMessage | null
    if (!data) return

    if (data.type === 'cached' && typeof data.id === 'number') {
      const job = pendingCacheJobs.get(data.id)
      if (job) {
        pendingCacheJobs.delete(data.id)
        job.resolve(Boolean(data.ok))
      }
    } else if (data.type === 'error') {
      const message = data.message || "Couldn't turn your speech into text. Try again."
      if (typeof data.id === 'number') {
        const job = pendingCacheJobs.get(data.id)
        if (job) {
          pendingCacheJobs.delete(data.id)
          job.reject(new Error(message))
        }
      } else {
        initializedVersion = null
      }
    } else if (data.type === 'stream-ready' && typeof data.streamId === 'number') {
      streamListeners.get(data.streamId)?.onReady()
    } else if (data.type === 'stream-progress' && typeof data.streamId === 'number') {
      streamListeners.get(data.streamId)?.onProgress(data.text ?? '', data.pending ?? '')
    } else if (data.type === 'stream-done' && typeof data.streamId === 'number') {
      const listener = streamListeners.get(data.streamId)
      streamListeners.delete(data.streamId)
      listener?.onDone(data.text ?? '')
    } else if (data.type === 'stream-error' && typeof data.streamId === 'number') {
      const listener = streamListeners.get(data.streamId)
      streamListeners.delete(data.streamId)
      listener?.onError(data.message || "Couldn't turn your speech into text. Try again.")
    } else if (data.type === 'engine-aborted') {
      resetWorker(data.message || 'Voice model ran out of memory.')
    }
  }
  instance.onerror = (event) => {
    resetWorker(event.message || 'Voice input stopped. Reload the page to use it again.')
  }
  worker = instance
  return instance
}

export function cacheWhistleFiles(version: string): Promise<boolean> {
  const instance = ensureWorker()
  const id = nextJobId++
  return new Promise((resolve, reject) => {
    pendingCacheJobs.set(id, { resolve, reject })
    instance.postMessage({ type: 'cache', id, version })
  })
}

export async function preloadWhistleIfCached(version: string): Promise<void> {
  if (!whistleSupported || !version) return
  requestPersistentStorage()
  if (initializedVersion === version) return
  if (!(await isWhistleCached(version))) return
  if (initializedVersion === version) return
  initializedVersion = version
  ensureWorker().postMessage({ type: 'init', version })
}

function mediaErrorMessage(caught: unknown): string {
  if (caught instanceof DOMException) {
    if (caught.name === 'NotAllowedError' || caught.name === 'PermissionDeniedError') {
      return 'The browser is not allowed to use the microphone.'
    }
    if (caught.name === 'NotFoundError' || caught.name === 'DevicesNotFoundError') {
      return 'No microphone found.'
    }
  }
  return caught instanceof Error ? caught.message : String(caught)
}

type ActiveWhistleSession = {
  runId: number
  streamId: number
  audioContext: AudioContext
  stream: MediaStream | null
  source: MediaStreamAudioSourceNode | null
  worklet: AudioWorkletNode | null
  sink: GainNode | null
  stopPending: boolean
  sentAudio: boolean
  ready: boolean
  heardSound: boolean
  receivedWords: boolean
  noAudioTimer: number | null
  silenceTimer: number | null
  processingTimer: number | null
  muteTimer: number | null
  onFlushed: (() => void) | null
}

function clearSessionTimers(session: ActiveWhistleSession): void {
  if (session.noAudioTimer !== null) {
    window.clearTimeout(session.noAudioTimer)
    session.noAudioTimer = null
  }
  if (session.silenceTimer !== null) {
    window.clearTimeout(session.silenceTimer)
    session.silenceTimer = null
  }
  if (session.processingTimer !== null) {
    window.clearTimeout(session.processingTimer)
    session.processingTimer = null
  }
  if (session.muteTimer !== null) {
    window.clearTimeout(session.muteTimer)
    session.muteTimer = null
  }
}

function teardownAudio(session: ActiveWhistleSession): void {
  session.audioContext.onstatechange = null
  if (session.worklet) {
    session.worklet.port.onmessage = null
  }
  session.source?.disconnect()
  session.worklet?.disconnect()
  session.sink?.disconnect()
  session.source = null
  session.worklet = null
  session.sink = null
  if (session.stream) {
    session.stream.getTracks().forEach((track) => {
      track.onended = null
      track.onmute = null
      track.onunmute = null
      track.stop()
    })
    session.stream = null
  }
  void session.audioContext.close().catch(() => {})
}

export type UseDictationOptions = {
  engine: VoiceEngineChoice | null
  speechVersion?: string
  onReplace: (spoken: string) => void
  onLevel?: (level: number) => void
}

export function useDictation({ engine, speechVersion, onReplace, onLevel }: UseDictationOptions) {
  const [state, setState] = useState<DictationState>({ kind: 'idle' })
  const recognitionRef = useRef<Recognition | null>(null)
  const whistleRef = useRef<ActiveWhistleSession | null>(null)
  const timerRef = useRef<number | null>(null)
  const runIdRef = useRef(0)
  const committedPartsRef = useRef<string[]>([])
  const onReplaceRef = useRef(onReplace)
  const onLevelRef = useRef(onLevel)

  useEffect(() => {
    onReplaceRef.current = onReplace
    onLevelRef.current = onLevel
  })

  const clearTimer = () => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current)
      timerRef.current = null
    }
  }

  const cleanupWhistle = () => {
    clearTimer()
    const session = whistleRef.current
    if (!session) return
    whistleRef.current = null
    clearSessionTimers(session)
    streamListeners.delete(session.streamId)
    teardownAudio(session)
    onLevelRef.current?.(0)
    ensureWorker().postMessage({ type: 'cancel', streamId: session.streamId })
  }

  const failWhistleSession = (session: ActiveWhistleSession, message: string) => {
    if (session.runId !== runIdRef.current) return
    runIdRef.current += 1
    clearTimer()
    clearSessionTimers(session)
    if (whistleRef.current === session) whistleRef.current = null
    streamListeners.delete(session.streamId)
    teardownAudio(session)
    onLevelRef.current?.(0)
    ensureWorker().postMessage({ type: 'cancel', streamId: session.streamId })
    setState({ kind: 'failed', message })
  }

  useEffect(() => {
    return () => {
      runIdRef.current += 1
      recognitionRef.current?.stop()
      recognitionRef.current = null
      cleanupWhistle()
    }
  }, [])

  const startBrowser = () => {
    if (!SpeechRecognition || recognitionRef.current) return
    const runId = ++runIdRef.current
    const listener = new SpeechRecognition()
    listener.continuous = true
    listener.interimResults = true
    listener.lang = navigator.language
    listener.onresult = (event) => {
      if (runId !== runIdRef.current) return
      onReplaceRef.current(mergeResults(event.results))
    }
    listener.onerror = (event) => {
      if (runId !== runIdRef.current) return
      if (event.error === 'no-speech' || event.error === 'aborted') return
      setState({ kind: 'failed', message: errorMessages[event.error] ?? `Dictation stopped: ${event.error}` })
    }
    listener.onend = () => {
      recognitionRef.current = null
      if (runId !== runIdRef.current) return
      setState((current) => (current.kind === 'listening' ? { kind: 'idle' } : current))
    }
    recognitionRef.current = listener
    setState({ kind: 'listening' })
    try {
      listener.start()
    } catch (caught) {
      recognitionRef.current = null
      setState({ kind: 'failed', message: mediaErrorMessage(caught) })
    }
  }

  const flushAndStopWhistle = (session: ActiveWhistleSession) => {
    clearTimer()
    clearSessionTimers(session)
    whistleRef.current = null
    onLevelRef.current?.(0)
    const worklet = session.worklet
    if (!worklet || (session.audioContext.state as string) !== 'running') {
      teardownAudio(session)
      if (session.runId === runIdRef.current) {
        ensureWorker().postMessage({ type: 'stop', streamId: session.streamId })
      }
      return
    }
    new Promise<void>((resolve) => {
      const timeout = window.setTimeout(() => {
        session.onFlushed = null
        resolve()
      }, flushTimeoutMs)
      session.onFlushed = () => {
        window.clearTimeout(timeout)
        resolve()
      }
      worklet.port.postMessage({ type: 'flush' })
    }).finally(() => {
      teardownAudio(session)
      if (session.runId === runIdRef.current) {
        ensureWorker().postMessage({ type: 'stop', streamId: session.streamId })
      }
    })
  }

  const armAudioDeadlines = (session: ActiveWhistleSession) => {
    if (!session.ready || !session.worklet || session.noAudioTimer !== null || session.sentAudio) return
    session.noAudioTimer = window.setTimeout(() => {
      session.noAudioTimer = null
      failWhistleSession(session, noSoundMessage)
    }, noAudioTimeoutMs)
  }

  const startWhistle = () => {
    if (!whistleSupported || !speechVersion || whistleRef.current) return
    const runId = ++runIdRef.current
    const streamId = nextStreamId++
    committedPartsRef.current = []

    let audioContext: AudioContext
    try {
      audioContext = new AudioContext()
    } catch (caught) {
      setState({ kind: 'failed', message: mediaErrorMessage(caught) })
      return
    }
    const resumePromise = audioContext.state !== 'running' ? audioContext.resume().catch(() => {}) : Promise.resolve()

    const session: ActiveWhistleSession = {
      runId,
      streamId,
      audioContext,
      stream: null,
      source: null,
      worklet: null,
      sink: null,
      stopPending: false,
      sentAudio: false,
      ready: false,
      heardSound: false,
      receivedWords: false,
      noAudioTimer: null,
      silenceTimer: null,
      processingTimer: null,
      muteTimer: null,
      onFlushed: null,
    }
    whistleRef.current = session
    setState({ kind: 'loading' })

    const instance = ensureWorker()
    initializedVersion = speechVersion
    streamListeners.set(streamId, {
      onReady: () => {
        if (runId !== runIdRef.current) return
        session.ready = true
        setState((current) => (current.kind === 'loading' ? { kind: 'listening' } : current))
        armAudioDeadlines(session)
      },
      onProgress: (text, pending) => {
        if (runId !== runIdRef.current) return
        const trimmed = text.trim()
        if (trimmed) committedPartsRef.current.push(trimmed)
        if (trimmed || pending.trim()) {
          session.receivedWords = true
          if (session.processingTimer !== null) {
            window.clearTimeout(session.processingTimer)
            session.processingTimer = null
          }
          setState((current) => (current.kind === 'listening' && current.processing ? { kind: 'listening' } : current))
        }
        onReplaceRef.current(joinTranscript(committedPartsRef.current, pending))
      },
      onDone: (text) => {
        if (runId !== runIdRef.current) return
        clearTimer()
        clearSessionTimers(session)
        const trimmed = text.trim()
        if (trimmed) committedPartsRef.current.push(trimmed)
        onReplaceRef.current(joinTranscript(committedPartsRef.current, ''))
        onLevelRef.current?.(0)
        setState({ kind: 'idle' })
      },
      onError: (message) => {
        if (runId !== runIdRef.current) return
        clearTimer()
        clearSessionTimers(session)
        if (whistleRef.current === session) whistleRef.current = null
        teardownAudio(session)
        onLevelRef.current?.(0)
        setState({ kind: 'failed', message })
      },
    })
    instance.postMessage({ type: 'start', streamId, version: speechVersion, language: whistleLanguage() })

    void (async () => {
      try {
        const stream = await navigator.mediaDevices.getUserMedia({ audio: true })
        if (runId !== runIdRef.current || session.stopPending) {
          stream.getTracks().forEach((track) => track.stop())
          teardownAudio(session)
          return
        }
        session.stream = stream

        const audioTrack = stream.getAudioTracks()[0]
        if (!audioTrack || audioTrack.readyState === 'ended') {
          failWhistleSession(session, 'No microphone found.')
          return
        }

        const startMuteTimer = () => {
          if (session.muteTimer !== null) return
          session.muteTimer = window.setTimeout(() => {
            session.muteTimer = null
            failWhistleSession(session, 'Microphone is muted. Check that no other app is using it.')
          }, muteTimeoutMs)
        }
        audioTrack.onended = () => {
          failWhistleSession(session, 'Microphone disconnected or taken by another app.')
        }
        audioTrack.onmute = () => {
          if (runId !== runIdRef.current || session.stopPending || whistleRef.current !== session) return
          startMuteTimer()
        }
        audioTrack.onunmute = () => {
          if (session.muteTimer !== null) {
            window.clearTimeout(session.muteTimer)
            session.muteTimer = null
          }
        }
        if (audioTrack.muted) {
          startMuteTimer()
        }

        await resumePromise
        if (runId !== runIdRef.current || session.stopPending) {
          teardownAudio(session)
          return
        }
        if ((audioContext.state as string) !== 'running') {
          try {
            await audioContext.resume()
          } catch {
            // Checked below.
          }
        }
        if (runId !== runIdRef.current || session.stopPending) {
          teardownAudio(session)
          return
        }
        if ((audioContext.state as string) !== 'running') {
          failWhistleSession(
            session,
            (audioContext.state as string) === 'interrupted'
              ? 'Microphone audio was interrupted by another app.'
              : 'Could not start microphone audio. Tap the mic to try again.',
          )
          return
        }

        audioContext.onstatechange = () => {
          if (runId !== runIdRef.current || session.stopPending || whistleRef.current !== session) return
          const ctxState = audioContext.state as string
          if (ctxState === 'running') return
          if (ctxState === 'closed') {
            failWhistleSession(session, 'Microphone audio stopped unexpectedly.')
            return
          }
          void audioContext.resume().then(
            () => {
              if (runId !== runIdRef.current || session.stopPending || whistleRef.current !== session) return
              if ((audioContext.state as string) !== 'running') {
                failWhistleSession(session, 'Microphone audio was interrupted. Tap the mic to try again.')
              }
            },
            () => {
              if (runId !== runIdRef.current || session.stopPending || whistleRef.current !== session) return
              failWhistleSession(session, 'Microphone audio was interrupted. Tap the mic to try again.')
            },
          )
        }

        await audioContext.audioWorklet.addModule('/speech-capture.js')
        if (runId !== runIdRef.current || session.stopPending) {
          teardownAudio(session)
          return
        }

        const source = audioContext.createMediaStreamSource(stream)
        const worklet = new AudioWorkletNode(audioContext, 'speech-capture', {
          numberOfInputs: 1,
          numberOfOutputs: 1,
          channelCount: 1,
        })
        const sink = audioContext.createGain()
        sink.gain.value = 0

        worklet.port.onmessage = (event: MessageEvent) => {
          const data = event.data as { type?: string; samples?: Float32Array; level?: number } | null
          if (!data) return
          if (data.type === 'chunk' && data.samples instanceof Float32Array) {
            if (runId !== runIdRef.current) return
            session.sentAudio = true
            if (session.noAudioTimer !== null) {
              window.clearTimeout(session.noAudioTimer)
              session.noAudioTimer = null
            }
            ensureWorker().postMessage({ type: 'chunk', streamId, samples: data.samples }, [data.samples.buffer])
          } else if (data.type === 'level' && typeof data.level === 'number') {
            if (runId !== runIdRef.current || session.stopPending) return
            const level = data.level
            session.sentAudio = true
            if (session.noAudioTimer !== null) {
              window.clearTimeout(session.noAudioTimer)
              session.noAudioTimer = null
            }
            onLevelRef.current?.(Math.min(1, Math.sqrt(Math.max(0, level))))

            if (!session.heardSound) {
              if (level >= digitalSilencePeak) {
                session.heardSound = true
                if (session.silenceTimer !== null) {
                  window.clearTimeout(session.silenceTimer)
                  session.silenceTimer = null
                }
              } else if (session.ready && session.silenceTimer === null) {
                session.silenceTimer = window.setTimeout(() => {
                  session.silenceTimer = null
                  failWhistleSession(session, noSoundMessage)
                }, silenceTimeoutMs)
              }
            }

            if (session.ready && !session.receivedWords && level >= speechLevelThreshold && session.processingTimer === null) {
              session.processingTimer = window.setTimeout(() => {
                session.processingTimer = null
                if (runId !== runIdRef.current || session.stopPending || session.receivedWords) return
                setState((current) => (current.kind === 'listening' ? { kind: 'listening', processing: true } : current))
              }, processingHintDelayMs)
            }
          } else if (data.type === 'flushed') {
            session.onFlushed?.()
            session.onFlushed = null
          }
        }

        source.connect(worklet)
        worklet.connect(sink)
        sink.connect(audioContext.destination)
        session.source = source
        session.worklet = worklet
        session.sink = sink
        armAudioDeadlines(session)

        timerRef.current = window.setTimeout(() => {
          if (whistleRef.current === session) {
            session.stopPending = true
            setState({ kind: 'transcribing' })
            flushAndStopWhistle(session)
          }
        }, maxRecordingMs)
      } catch (caught) {
        if (runId !== runIdRef.current) {
          teardownAudio(session)
          return
        }
        clearTimer()
        clearSessionTimers(session)
        if (whistleRef.current === session) whistleRef.current = null
        streamListeners.delete(streamId)
        teardownAudio(session)
        onLevelRef.current?.(0)
        ensureWorker().postMessage({ type: 'cancel', streamId })
        setState({ kind: 'failed', message: mediaErrorMessage(caught) })
      }
    })()
  }

  const start = () => {
    if (state.kind === 'loading' || state.kind === 'listening' || state.kind === 'transcribing') return
    if (engine === 'whistle') startWhistle()
    else if (engine === 'browser') startBrowser()
  }

  const stop = () => {
    if (whistleRef.current) {
      const session = whistleRef.current
      session.stopPending = true
      if (!session.worklet || !session.sentAudio) {
        clearTimer()
        clearSessionTimers(session)
        whistleRef.current = null
        streamListeners.delete(session.streamId)
        teardownAudio(session)
        onLevelRef.current?.(0)
        ensureWorker().postMessage({ type: 'cancel', streamId: session.streamId })
        setState({ kind: 'idle' })
        return
      }
      setState({ kind: 'transcribing' })
      flushAndStopWhistle(session)
      return
    }
    recognitionRef.current?.stop()
  }

  const cancel = () => {
    runIdRef.current += 1
    recognitionRef.current?.stop()
    recognitionRef.current = null
    cleanupWhistle()
    setState({ kind: 'idle' })
  }

  return {
    state,
    toggle: state.kind === 'listening' || state.kind === 'loading' ? stop : start,
    stop,
    cancel,
  }
}
