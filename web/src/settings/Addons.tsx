import { useState, type ChangeEvent } from 'react'
import { apiDelete, apiPost, apiPut, errorMessage, useApi } from '../api'

type Addon = {
  id: string
  name: string
  protocol: string
  builtin: boolean
  enabled: boolean
  removed: boolean
  problem?: string
  installed: boolean
  programPath?: string
  commandLine?: string
  installHelp?: string
  notes?: string
  unavailableFeatures?: string[]
}

type Draft =
  | { kind: 'closed' }
  | { kind: 'editing'; manifest: string; error?: string }
  | { kind: 'checking'; manifest: string }
  | { kind: 'confirming'; manifest: string; addon: Addon; error?: string }
  | { kind: 'adding'; manifest: string; addon: Addon }

function describe(addon: Addon): string {
  if (addon.removed) return 'Removed'
  if (addon.problem) return addon.problem
  if (!addon.installed) return 'Its program is not installed on this computer'
  return addon.enabled ? 'On' : 'Off'
}

export default function Addons() {
  const addons = useApi<Addon[]>('/api/addons')
  const agents = useApi('/api/agents')
  const prompt = useApi<{ prompt: string }>('/api/addons/prompt')
  const [draft, setDraft] = useState<Draft>({ kind: 'closed' })
  const [failure, setFailure] = useState('')
  const [copied, setCopied] = useState(false)

  if (!addons.data) return null

  const change = async (request: () => Promise<unknown>) => {
    setFailure('')
    try {
      await request()
      addons.reload()
      agents.reload()
    } catch (caught) {
      setFailure(errorMessage(caught))
    }
  }

  const readFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (file) setDraft({ kind: 'editing', manifest: await file.text() })
  }

  const check = async (manifest: string) => {
    setDraft({ kind: 'checking', manifest })
    try {
      const addon = await apiPost<Addon>('/api/addons/check', { manifest })
      setDraft({ kind: 'confirming', manifest, addon })
    } catch (caught) {
      setDraft({ kind: 'editing', manifest, error: errorMessage(caught) })
    }
  }

  const add = async (manifest: string, addon: Addon) => {
    setDraft({ kind: 'adding', manifest, addon })
    try {
      await apiPost('/api/addons', { manifest })
      setDraft({ kind: 'closed' })
      addons.reload()
      agents.reload()
    } catch (caught) {
      setDraft({ kind: 'confirming', manifest, addon, error: errorMessage(caught) })
    }
  }

  const copyPrompt = async () => {
    try {
      await navigator.clipboard.writeText(prompt.data?.prompt ?? '')
      setCopied(true)
    } catch (caught) {
      setFailure(errorMessage(caught))
    }
  }

  return (
    <section className="settings-card">
      {addons.data.map((addon) => (
        <div className="settings-row addon-row" key={addon.id}>
          <div className="settings-row-main">
            <div className="settings-row-title">{addon.name}</div>
            <div className="settings-row-sub">{describe(addon)}</div>
            {addon.commandLine && !addon.removed && <div className="settings-row-sub addon-command">{addon.commandLine}</div>}
            {!addon.installed && !addon.removed && addon.installHelp && (
              <a className="link-button" href={addon.installHelp} target="_blank" rel="noreferrer">
                How to install
              </a>
            )}
            {addon.unavailableFeatures && (
              <div className="settings-row-sub">Not available in Tether yet: {addon.unavailableFeatures.join(', ')}</div>
            )}
          </div>
          <div className="addon-actions">
            {addon.removed ? (
              <button type="button" className="settings-pill settings-pill-action" onClick={() => change(() => apiPost(`/api/addons/${addon.id}/restore`, {}))}>
                Restore
              </button>
            ) : (
              <>
                {!addon.problem && (
                  <button
                    type="button"
                    className={`settings-pill ${addon.enabled ? 'settings-pill-ok' : 'settings-pill-off'}`}
                    onClick={() => change(() => apiPut(`/api/addons/${addon.id}`, { enabled: !addon.enabled }))}
                  >
                    {addon.enabled ? 'On' : 'Off'}
                  </button>
                )}
                <button type="button" className="link-button" onClick={() => change(() => apiDelete(`/api/addons/${addon.id}`))}>
                  Remove
                </button>
              </>
            )}
          </div>
        </div>
      ))}
      {failure && <p className="form-error settings-row-message">{failure}</p>}

      {draft.kind === 'closed' && (
        <div className="addon-panel">
          <button type="button" className="secondary-button" onClick={() => setDraft({ kind: 'editing', manifest: '' })}>
            Add an agent
          </button>
          <button type="button" className="secondary-button" onClick={copyPrompt} disabled={!prompt.data}>
            {copied ? 'Copied' : 'Copy prompt for your AI'}
          </button>
        </div>
      )}
      {(draft.kind === 'editing' || draft.kind === 'checking') && (
        <div className="addon-panel">
          <input type="file" accept=".json,application/json" onChange={readFile} aria-label="Add-on file" />
          <textarea
            className="addon-text"
            rows={8}
            placeholder="…or paste the JSON here"
            value={draft.manifest}
            onChange={(event) => setDraft({ kind: 'editing', manifest: event.target.value })}
            aria-label="Add-on JSON"
          />
          {draft.kind === 'editing' && draft.error && <p className="form-error">{draft.error}</p>}
          <button type="button" className="primary-button" disabled={draft.kind === 'checking' || draft.manifest.trim() === ''} onClick={() => check(draft.manifest)}>
            {draft.kind === 'checking' ? 'Checking…' : 'Check'}
          </button>
          <button type="button" className="secondary-button" onClick={() => setDraft({ kind: 'closed' })}>
            Cancel
          </button>
        </div>
      )}
      {(draft.kind === 'confirming' || draft.kind === 'adding') && (
        <div className="addon-panel">
          <p>
            <strong>{draft.addon.name}</strong> will run this program on your computer. Add it only if you trust where the file came from.
          </p>
          <pre className="code-block">
            {draft.addon.commandLine}
            {'\n'}
            {draft.addon.programPath ?? '(not installed yet)'}
          </pre>
          <p className="hint">
            {draft.addon.protocol === 'command'
              ? 'This agent can’t ask you before it runs tools. It does whatever its command and its own settings allow.'
              : 'Tether can only ask you about what the agent asks about; its own settings may let it act without asking.'}
          </p>
          {draft.addon.unavailableFeatures && <p className="hint">Not available in Tether yet: {draft.addon.unavailableFeatures.join(', ')}</p>}
          {draft.kind === 'confirming' && draft.error && <p className="form-error">{draft.error}</p>}
          <button type="button" className="primary-button" disabled={draft.kind === 'adding'} onClick={() => add(draft.manifest, draft.addon)}>
            {draft.kind === 'adding' ? 'Adding…' : 'Add this agent'}
          </button>
          <button type="button" className="secondary-button" onClick={() => setDraft({ kind: 'editing', manifest: draft.manifest })}>
            Back
          </button>
        </div>
      )}
    </section>
  )
}
