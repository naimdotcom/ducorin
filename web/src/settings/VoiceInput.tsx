import { ChevronDown, ChevronRight } from 'lucide-react'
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
  const [pickerOpen, setPickerOpen] = useState(false)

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
      selectEngine('whistle')
    } catch (caught) {
      setInstallError(errorMessage(caught))
    } finally {
      setInstalling(false)
    }
  }

  const onWhistleToggle = () => {
    if (!installed) {
      void downloadWhistle()
      return
    }
    if (!whistleSelectable) return
    selectEngine(selectedEngine === 'whistle' ? 'browser' : 'whistle')
  }

  const whistleSubtitle = !whistleSupported
    ? 'Requires HTTPS or localhost'
    : !installed
      ? installing
        ? 'Downloading Whistle (18 MB)…'
        : 'Whistle · not installed'
      : cachedOnPhone
        ? 'Whistle · saved on this phone'
        : 'Whistle · ready on this device'

  return (
    <section className="settings-card">
      <button
        type="button"
        className="settings-row settings-row-button"
        aria-expanded={pickerOpen}
        onClick={() => setPickerOpen((open) => !open)}
      >
        <div className="settings-row-main">
          <div className="settings-row-title">Voice dictation</div>
          <div className="settings-row-sub">
            {selectedEngine === 'whistle' ? 'Whistle (on this device)' : 'Browser speech'}
          </div>
        </div>
        {pickerOpen ? (
          <ChevronDown size={18} strokeWidth={1.8} className="settings-row-chevron" aria-hidden="true" />
        ) : (
          <ChevronRight size={18} strokeWidth={1.8} className="settings-row-chevron" aria-hidden="true" />
        )}
      </button>

      {pickerOpen && (
        <div className="voice-picker-panel" role="radiogroup" aria-label="Voice input engine">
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
              <span className="voice-option-name">Browser speech</span>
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
              <span className="voice-option-note">
                English, German, French, Spanish, Italian, Dutch, Polish
              </span>
            </span>
          </label>
        </div>
      )}

      <div className="settings-row">
        <div className="settings-row-main">
          <div className="settings-row-title">On-device model</div>
          <div className="settings-row-sub">{whistleSubtitle}</div>
        </div>
        <button
          type="button"
          role="switch"
          aria-checked={selectedEngine === 'whistle' && whistleSelectable}
          aria-label="Use on-device Whistle model"
          className={`settings-switch${selectedEngine === 'whistle' && whistleSelectable ? ' is-on' : ''}`}
          disabled={installing || (installed && !whistleSelectable)}
          onClick={onWhistleToggle}
        >
          <span className="settings-switch-thumb" />
        </button>
      </div>

      {(installError || speech.error) && (
        <p className="form-error settings-row-message">{installError ?? speech.error?.message}</p>
      )}
    </section>
  )
}
