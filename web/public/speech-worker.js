const CACHE_PREFIX = 'ducorin-speech-'

let loadedEngine = null
let loadedVersion = null
let streamActive = false

let pendingInitVersion = null
const pendingCacheRequests = []
let currentStream = null
let loopRunning = false

function speechBaseUrl(version) {
  return `/api/speech/files/${encodeURIComponent(version)}`
}

async function deleteOldCaches(currentCacheName) {
  if (typeof caches === 'undefined') return
  try {
    const names = await caches.keys()
    await Promise.all(
      names
        .filter((name) => name.startsWith(CACHE_PREFIX) && name !== currentCacheName)
        .map((name) => caches.delete(name)),
    )
  } catch {
    // Ignore cache cleanup failures.
  }
}

async function openSpeechCache(version) {
  if (typeof caches === 'undefined') return null
  const cacheName = `${CACHE_PREFIX}${version}`
  await deleteOldCaches(cacheName)
  try {
    return await caches.open(cacheName)
  } catch {
    return null
  }
}

async function getFileResponse(cache, url) {
  if (cache) {
    try {
      const cached = await cache.match(url)
      if (cached) return cached
    } catch {
      // Fall through to network fetch.
    }
  }
  const response = await fetch(url)
  if (!response.ok) {
    throw new Error(`Failed to load Whistle (${response.status})`)
  }
  if (cache) {
    try {
      await cache.put(url, response.clone())
    } catch {
      // Still use the fetched bytes if storing fails.
    }
  }
  return response
}

async function cacheFiles(version) {
  const cache = await openSpeechCache(version)
  if (!cache) return false
  const base = speechBaseUrl(version)
  await Promise.all([
    getFileResponse(cache, `${base}/cactus.js`),
    getFileResponse(cache, `${base}/cactus.wasm`),
    getFileResponse(cache, `${base}/whistle.cact`),
  ])
  return true
}

function isEngineAbortError(error) {
  if (typeof WebAssembly !== 'undefined' && error instanceof WebAssembly.RuntimeError) return true
  if (error instanceof RangeError) return true
  const message = error instanceof Error ? error.message : String(error)
  return /abort|out of memory|oom|cannot enlarge memory/i.test(message)
}

function failAbortedEngine(message) {
  loadedEngine = null
  loadedVersion = null
  streamActive = false
  pendingInitVersion = null
  if (currentStream) {
    const stream = currentStream
    currentStream = null
    stream.cancelled = true
    stream.chunks.length = 0
    self.postMessage({ type: 'stream-error', streamId: stream.id, message })
  }
  self.postMessage({ type: 'engine-aborted', message })
}

self.addEventListener('error', (event) => {
  failAbortedEngine(event.message || 'Voice model crashed.')
})

self.addEventListener('unhandledrejection', (event) => {
  const reason = event.reason
  failAbortedEngine(reason instanceof Error ? reason.message : String(reason || 'Voice model crashed.'))
})

async function ensureEngine(version) {
  if (loadedEngine && loadedVersion === version) {
    return loadedEngine
  }
  if (streamActive && loadedEngine) {
    safeStopStream(loadedEngine)
  }

  const cache = await openSpeechCache(version)
  const base = speechBaseUrl(version)

  const jsResponse = await getFileResponse(cache, `${base}/cactus.js`)
  const jsUrl = URL.createObjectURL(await jsResponse.blob())
  try {
    importScripts(jsUrl)
  } finally {
    URL.revokeObjectURL(jsUrl)
  }

  // The engine resolves its own files next to this worker, not next to cactus.js, so it gets the bytes.
  const wasmResponse = await getFileResponse(cache, `${base}/cactus.wasm`)
  const engine = await createCactus({
    wasmBinary: await wasmResponse.arrayBuffer(),
    onAbort: (reason) => {
      failAbortedEngine(typeof reason === 'string' && reason ? reason : 'Voice model ran out of memory.')
    },
  })

  const modelResponse = await getFileResponse(cache, `${base}/whistle.cact`)
  const model = new Uint8Array(await modelResponse.arrayBuffer())
  const pointer = engine._malloc(model.length)
  if (!pointer) {
    throw new Error('Out of memory loading Whistle model')
  }
  engine.HEAPU8.set(model, pointer)
  const loadCode = engine.ccall('cactus_load', 'number', ['number', 'number'], [pointer, BigInt(model.length)])
  if (loadCode < 0) {
    const message = engine.ccall('cactus_last_error', 'string') || 'Failed to load Whistle model'
    throw new Error(message)
  }

  loadedEngine = engine
  loadedVersion = version
  streamActive = false
  return engine
}

function mergeChunks(chunks) {
  if (chunks.length === 1) return chunks[0]
  let total = 0
  for (let i = 0; i < chunks.length; i++) {
    total += chunks[i].length
  }
  const merged = new Float32Array(total)
  let offset = 0
  for (let i = 0; i < chunks.length; i++) {
    merged.set(chunks[i], offset)
    offset += chunks[i].length
  }
  return merged
}

function streamProcess(engine, samples, language) {
  const count = samples.length
  const capacity = Math.max(65536, 65536 + Math.ceil((count / 16000) * 100))
  const samplesPtr = engine._malloc(count * 4)
  const outPtr = engine._malloc(capacity)
  if (!samplesPtr || !outPtr) {
    if (samplesPtr) engine._free(samplesPtr)
    if (outPtr) engine._free(outPtr)
    throw new Error('Out of memory during transcription')
  }
  streamActive = true
  try {
    // Create the Float32Array view after all _malloc calls because WASM heap growth can move the buffer.
    new Float32Array(engine.HEAPU8.buffer, samplesPtr, count).set(samples)
    const code = engine.ccall(
      'cactus_stream_transcribe_process',
      'number',
      ['number', 'number', 'string', 'string', 'number', 'number'],
      [samplesPtr, count, language, null, outPtr, capacity],
    )
    if (code < 0) {
      const message = engine.ccall('cactus_last_error', 'string') || 'Transcription failed'
      throw new Error(message)
    }
    const parsed = JSON.parse(engine.UTF8ToString(outPtr))
    return {
      text: typeof parsed.text === 'string' ? parsed.text : '',
      pending: typeof parsed.pending === 'string' ? parsed.pending : '',
    }
  } finally {
    engine._free(samplesPtr)
    engine._free(outPtr)
  }
}

function streamStop(engine) {
  const capacity = 65536
  const outPtr = engine._malloc(capacity)
  if (!outPtr) {
    streamActive = false
    throw new Error('Out of memory during transcription')
  }
  try {
    const code = engine.ccall('cactus_stream_transcribe_stop', 'number', ['number', 'number'], [outPtr, capacity])
    if (code < 0) {
      const message = engine.ccall('cactus_last_error', 'string') || 'Transcription failed'
      throw new Error(message)
    }
    const parsed = JSON.parse(engine.UTF8ToString(outPtr))
    return typeof parsed.text === 'string' ? parsed.text : ''
  } finally {
    streamActive = false
    engine._free(outPtr)
  }
}

function safeStopStream(engine) {
  if (!streamActive || !engine) {
    streamActive = false
    return
  }
  try {
    streamStop(engine)
  } catch {
    streamActive = false
  }
}

async function processStreamStep() {
  const stream = currentStream
  if (!stream) return false

  if (stream.cancelled) {
    safeStopStream(loadedEngine)
    if (currentStream === stream) currentStream = null
    return true
  }

  try {
    const engine = await ensureEngine(stream.version)
    if (stream.cancelled || currentStream !== stream) {
      safeStopStream(engine)
      if (currentStream === stream) currentStream = null
      return true
    }

    if (!stream.readySent) {
      // A recording dropped before its stop must not leave words behind for this one.
      safeStopStream(engine)
      stream.readySent = true
      self.postMessage({ type: 'stream-ready', streamId: stream.id })
    }

    if (stream.chunks.length > 0) {
      const batch = stream.chunks.splice(0, stream.chunks.length)
      const samples = mergeChunks(batch)
      const result = streamProcess(engine, samples, stream.language)
      if (stream.cancelled || currentStream !== stream) {
        safeStopStream(engine)
        if (currentStream === stream) currentStream = null
        return true
      }
      self.postMessage({
        type: 'stream-progress',
        streamId: stream.id,
        text: result.text,
        pending: result.pending,
      })
      return true
    }

    if (stream.stopRequested) {
      const text = streamActive ? streamStop(engine) : ''
      if (!stream.cancelled && currentStream === stream) {
        self.postMessage({ type: 'stream-done', streamId: stream.id, text })
      }
      if (currentStream === stream) currentStream = null
      return true
    }
  } catch (error) {
    if (currentStream !== stream) return true
    const message = error instanceof Error ? error.message : String(error)
    if (isEngineAbortError(error) || !loadedEngine) {
      failAbortedEngine(message)
      return true
    }
    safeStopStream(loadedEngine)
    stream.cancelled = true
    stream.chunks.length = 0
    currentStream = null
    self.postMessage({
      type: 'stream-error',
      streamId: stream.id,
      message,
    })
    return true
  }

  return false
}

async function runLoop() {
  if (loopRunning) return
  loopRunning = true
  try {
    while (true) {
      if (pendingCacheRequests.length > 0) {
        const req = pendingCacheRequests.shift()
        try {
          const ok = await cacheFiles(req.version)
          self.postMessage({ type: 'cached', id: req.id, ok })
        } catch (error) {
          self.postMessage({
            type: 'error',
            id: req.id,
            message: error instanceof Error ? error.message : String(error),
          })
        }
        continue
      }

      if (currentStream) {
        const didWork = await processStreamStep()
        if (didWork) continue
      }

      if (pendingInitVersion) {
        const version = pendingInitVersion
        pendingInitVersion = null
        try {
          await ensureEngine(version)
          self.postMessage({ type: 'ready', version })
        } catch (error) {
          self.postMessage({
            type: 'error',
            message: error instanceof Error ? error.message : String(error),
          })
        }
        continue
      }

      break
    }
  } finally {
    loopRunning = false
  }
}

self.onmessage = (event) => {
  const message = event.data
  if (!message || typeof message.type !== 'string') return

  if (message.type === 'cache') {
    pendingCacheRequests.push({ id: message.id, version: message.version })
  } else if (message.type === 'init') {
    pendingInitVersion = message.version
  } else if (message.type === 'start') {
    if (currentStream) {
      currentStream.cancelled = true
      currentStream.chunks.length = 0
    }
    currentStream = {
      id: message.streamId,
      version: message.version,
      language: message.language,
      chunks: [],
      stopRequested: false,
      cancelled: false,
      readySent: false,
    }
  } else if (message.type === 'chunk') {
    if (currentStream && currentStream.id === message.streamId && !currentStream.cancelled && !currentStream.stopRequested) {
      currentStream.chunks.push(message.samples)
    }
  } else if (message.type === 'stop') {
    if (currentStream && currentStream.id === message.streamId && !currentStream.cancelled) {
      currentStream.stopRequested = true
    }
  } else if (message.type === 'cancel') {
    if (currentStream && currentStream.id === message.streamId) {
      currentStream.cancelled = true
      currentStream.chunks.length = 0
    }
  }

  void runLoop()
}
