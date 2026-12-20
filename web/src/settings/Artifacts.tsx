import { ChevronLeft } from 'lucide-react'
import { useState } from 'react'
import { apiPut, errorMessage, useApi } from '../api'
import type { ArtifactSettings } from '../chat/artifactHelpers'
import IconLink from '../components/IconLink'
import { SwitchRow } from './Switch'
import '../pages/settings.css'

export default function Artifacts() {
  const settings = useApi<ArtifactSettings>('/api/artifacts/settings')
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState<string>()

  const current = settings.data ?? { enabled: true, allowHtmlScripts: false }

  const update = async (next: ArtifactSettings) => {
    setSaving(true)
    setSaveError(undefined)
    try {
      await apiPut<ArtifactSettings>('/api/artifacts/settings', next)
      settings.reload()
    } catch (caught) {
      setSaveError(errorMessage(caught))
    } finally {
      setSaving(false)
    }
  }

  return (
    <main className="page settings-page">
      <header className="page-header">
        <IconLink href="/settings" label="Settings">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Artifacts</h1>
      </header>

      <div className="settings-section-label">Preview on phone</div>
      <section className="ui-group" aria-label="Artifact settings">
        <SwitchRow
          title="Artifact viewer (.md & .html)"
          subtitle="Open markdown plans and HTML artifacts right inside Tether. New chats ask agents to save them in .tether-artifacts/ (excluded from git)."
          checked={current.enabled}
          disabled={saving || !settings.data}
          onChange={(enabled) => void update({ ...current, enabled })}
        />
        <SwitchRow
          title="Allow scripts in HTML previews"
          subtitle="Off by default. Even when enabled, HTML runs inside a sandboxed iframe with no access to your login or Tether API."
          checked={current.allowHtmlScripts}
          disabled={saving || !settings.data || !current.enabled}
          onChange={(allowHtmlScripts) => void update({ ...current, allowHtmlScripts })}
        />
      </section>

      {(saveError || settings.error) && (
        <p className="form-error settings-row-message">{saveError ?? settings.error?.message}</p>
      )}
      <p className="hint settings-row-message">
        Only .md and .html files inside allowed project folders or agent artifact folders can be
        opened. Source code files, secrets, and binaries are blocked.
      </p>
    </main>
  )
}
