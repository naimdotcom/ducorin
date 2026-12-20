import { Check, ChevronLeft } from 'lucide-react'
import { useEffect, useState } from 'react'
import { apiPost, errorMessage, useApi } from '../api'
import IconLink from '../components/IconLink'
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
import '../pages/settings.css'
import { SwitchRow } from './Switch'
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
    <main className="page settings-page">
      <header className="page-header">
        <IconLink href="/settings" label="Settings">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Voice</h1>
      </header>

      <div className="settings-section-label">Dictation engine</div>
      <section className="ui-group" role="radiogroup" aria-label="Voice input engine">
        <label
          className={`ui-row ui-row-flush voice-row${!browserSpeechSupported ? ' ui-row-dim' : ''}`}
        >
          <input
            className="sr-only"
            type="radio"
            name="voice-engine"
            value="browser"
            checked={selectedEngine === 'browser'}
            disabled={!browserSpeechSupported}
            onChange={() => selectEngine('browser')}
          />
          <div className="ui-row-main">
            <div className="ui-row-title">Browser speech</div>
            <div className="ui-row-sub settings-wrap-sub">
              {browserSpeechSupported
                ? 'Built-in browser recognition'
                : 'Not supported in this browser'}
            </div>
          </div>
          <span
            className={`voice-radio${selectedEngine === 'browser' ? ' is-selected' : ''}`}
            aria-hidden="true"
          >
            {selectedEngine === 'browser' && <Check size={14} strokeWidth={2.6} />}
          </span>
        </label>

        <label
          className={`ui-row ui-row-flush voice-row${!whistleSelectable ? ' ui-row-dim' : ''}`}
        >
          <input
            className="sr-only"
            type="radio"
            name="voice-engine"
            value="whistle"
            checked={selectedEngine === 'whistle'}
            disabled={!whistleSelectable}
            onChange={() => selectEngine('whistle')}
          />
          <div className="ui-row-main">
            <div className="ui-row-title">Whistle (on this device)</div>
            <div className="ui-row-sub settings-wrap-sub">
              English, German, French, Spanish, Italian, Dutch, Polish
            </div>
          </div>
          <span
            className={`voice-radio${selectedEngine === 'whistle' ? ' is-selected' : ''}`}
            aria-hidden="true"
          >
            {selectedEngine === 'whistle' && <Check size={14} strokeWidth={2.6} />}
          </span>
        </label>
      </section>

      <div className="settings-section-label">On-device model</div>
      <section className="ui-group">
        <SwitchRow
          title="On-device model"
          subtitle={whistleSubtitle}
          checked={selectedEngine === 'whistle' && whistleSelectable}
          disabled={installing || (installed && !whistleSelectable)}
          onChange={onWhistleToggle}
        />
        {!installed && whistleSupported && (
          <div className="settings-group-footer">
            <button
              type="button"
              className="btn btn-primary btn-block"
              disabled={installing}
              onClick={() => void downloadWhistle()}
            >
              {installing ? 'Downloading Whistle…' : 'Install Whistle model (18 MB)'}
            </button>
          </div>
        )}
        {(installError || speech.error) && (
          <p className="form-error settings-row-message">{installError ?? speech.error?.message}</p>
        )}
      </section>
    </main>
  )
}
