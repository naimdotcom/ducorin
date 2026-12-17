import { useEffect, useState } from 'react'
import { apiPost, errorMessage, useApi } from '../api'
import {
  browserSpeechSupported,
  cacheWhistleFiles,
  getStoredVoiceEngine,
  requestPersistentStorage,
  resolveVoiceEngine,
  setStoredVoiceEngine,
  useWhistleCached,
  whistleSupported,
  type SpeechStatus,
  type VoiceEngineChoice,
} from '../voice'
import './voiceInput.css'

export default function VoiceInput() {
  const speech = useApi<SpeechStatus>('/api/speech')
  const [storedChoice, setStoredChoice] = useState<VoiceEngineChoice | null>(getStoredVoiceEngine)
  const [installing, setInstalling] = useState(false)
  const [installError, setInstallError] = useState<string>()

  const installed = speech.data?.installed ?? false
  const activeEngine = resolveVoiceEngine(speech.data)
  const selectedEngine: VoiceEngineChoice = storedChoice ?? activeEngine ?? 'browser'
  const whistleSelectable = installed && whistleSupported
  const [cachedOnPhone, setCachedOnPhone] = useWhistleCached(speech.data?.version, whistleSelectable)

  useEffect(() => {
    if (selectedEngine === 'whistle' && whistleSelectable) {
      requestPersistentStorage()
    }
  }, [selectedEngine, whistleSelectable])

  const selectEngine = (choice: VoiceEngineChoice) => {
    setStoredVoiceEngine(choice)
    setStoredChoice(choice)
    if (choice === 'whistle') requestPersistentStorage()
  }

  const downloadWhistle = async () => {
    setInstalling(true)
    setInstallError(undefined)
    try {
      const status = await apiPost<SpeechStatus>('/api/speech/install', {})
      speech.reload()
      if (whistleSupported && status.version) {
        requestPersistentStorage()
        const saved = await cacheWhistleFiles(status.version).catch(() => false)
        setCachedOnPhone(saved)
      }
    } catch (caught) {
      setInstallError(errorMessage(caught))
    } finally {
      setInstalling(false)
    }
  }

  return (
    <section className="card">
      <h2>Voice input</h2>

      <div className="voice-options" role="radiogroup" aria-label="Voice input engine">
        <label
          className={`voice-option${selectedEngine === 'browser' ? ' voice-option-selected' : ''}${
            !browserSpeechSupported ? ' voice-option-disabled' : ''
          }`}
        >
          <input
            type="radio"
            name="voice-engine"
            value="browser"
            checked={selectedEngine === 'browser'}
            disabled={!browserSpeechSupported}
            onChange={() => selectEngine('browser')}
          />
          <span className="voice-option-detail">
            <span className="voice-option-name">Browser</span>
            {!browserSpeechSupported && <span className="voice-option-note">Not supported in this browser</span>}
          </span>
        </label>

        <label
          className={`voice-option${selectedEngine === 'whistle' ? ' voice-option-selected' : ''}${
            !whistleSelectable ? ' voice-option-disabled' : ''
          }`}
        >
          <input
            type="radio"
            name="voice-engine"
            value="whistle"
            checked={selectedEngine === 'whistle'}
            disabled={!whistleSelectable}
            onChange={() => selectEngine('whistle')}
          />
          <span className="voice-option-detail">
            <span className="voice-option-name">Whistle (on this device)</span>
            {!whistleSupported ? (
              <span className="voice-option-note">Requires HTTPS or localhost with WebAssembly and microphone access</span>
            ) : !installed ? (
              <span className="voice-option-note">Download Whistle below to use it</span>
            ) : (
              <span className="voice-option-note">
                {cachedOnPhone ? 'Saved on this phone' : 'Will be saved on this phone the first time you use it'}
              </span>
            )}
          </span>
        </label>
      </div>

      {speech.data && !installed && (
        <div className="voice-actions">
          <button type="button" className="secondary-button" onClick={downloadWhistle} disabled={installing}>
            {installing ? 'Downloading Whistle…' : 'Download Whistle (18 MB)'}
          </button>
        </div>
      )}

      {(installError || speech.error) && <p className="form-error">{installError ?? speech.error?.message}</p>}

      <div className="voice-info">
        <p className="hint">
          Audio is transcribed on this device and is not sent anywhere. Whistle covers English, German, French, Spanish,
          Italian, Dutch, and Polish; for other languages, use Browser.
        </p>
        <p className="hint">Whistle by Cactus Compute (Apache-2.0). Saved on this device only.</p>
      </div>
    </section>
  )
}
