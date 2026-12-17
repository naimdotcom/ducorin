const TARGET_RATE = 16000
const LEVEL_INTERVAL = TARGET_RATE / 10

class SpeechCaptureProcessor extends AudioWorkletProcessor {
  constructor() {
    super()
    this.sourceRate = sampleRate
    this.ratio = this.sourceRate / TARGET_RATE
    this.buffer = new Float32Array(TARGET_RATE)
    this.offset = 0
    this.srcPos = 0
    this.prevSample = 0
    this.hasPrev = false
    this.monoScratch = new Float32Array(128)
    this.windowPeak = 0
    this.levelSamples = 0
    this.stopped = false

    this.port.onmessage = (event) => {
      if (event.data?.type === 'flush') {
        this.flush()
        this.stopped = true
      }
    }
  }

  pushSample(sample) {
    const clamped = sample < -1 ? -1 : sample > 1 ? 1 : sample
    const abs = clamped < 0 ? -clamped : clamped
    if (abs > this.windowPeak) this.windowPeak = abs
    this.levelSamples++
    if (this.levelSamples >= LEVEL_INTERVAL) {
      this.port.postMessage({ type: 'level', level: this.windowPeak })
      this.windowPeak = 0
      this.levelSamples = 0
    }
    this.buffer[this.offset++] = clamped
    if (this.offset === this.buffer.length) {
      const chunk = this.buffer
      this.buffer = new Float32Array(TARGET_RATE)
      this.offset = 0
      this.port.postMessage({ type: 'chunk', samples: chunk }, [chunk.buffer])
    }
  }

  flush() {
    if (this.offset > 0) {
      const tail = this.buffer.slice(0, this.offset)
      this.offset = 0
      this.port.postMessage({ type: 'chunk', samples: tail }, [tail.buffer])
    }
    this.port.postMessage({ type: 'flushed' })
  }

  toMono(channels) {
    const frames = channels[0].length
    if (channels.length === 1) return channels[0]
    if (this.monoScratch.length < frames) {
      this.monoScratch = new Float32Array(frames)
    }
    const mono = this.monoScratch
    const count = channels.length
    for (let i = 0; i < frames; i++) {
      let sum = 0
      for (let c = 0; c < count; c++) {
        sum += channels[c][i]
      }
      mono[i] = sum / count
    }
    return frames === mono.length ? mono : mono.subarray(0, frames)
  }

  process(inputs) {
    if (this.stopped) return false
    const input = inputs[0]
    if (!input || input.length === 0 || input[0].length === 0) return true

    const mono = this.toMono(input)
    const frames = mono.length

    if (this.sourceRate === TARGET_RATE) {
      for (let i = 0; i < frames; i++) {
        this.pushSample(mono[i])
      }
      return true
    }

    if (!this.hasPrev) {
      this.prevSample = mono[0]
      this.hasPrev = true
      this.srcPos = 0
    }

    while (this.srcPos < frames - 1) {
      let sample
      if (this.srcPos < 0) {
        const frac = this.srcPos + 1
        sample = this.prevSample + (mono[0] - this.prevSample) * frac
      } else {
        const index = Math.floor(this.srcPos)
        const frac = this.srcPos - index
        sample = mono[index] + (mono[index + 1] - mono[index]) * frac
      }
      this.pushSample(sample)
      this.srcPos += this.ratio
    }

    this.prevSample = mono[frames - 1]
    this.srcPos -= frames
    return true
  }
}

registerProcessor('speech-capture', SpeechCaptureProcessor)
