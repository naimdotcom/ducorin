import { Check } from 'lucide-react'
import { useState } from 'react'
import { apiDelete, apiPost, errorMessage, useApi } from '../api'

type Connection = { connected: boolean; settingsPath: string; error?: string }

type ChangeState = { kind: 'ready' } | { kind: 'saving' } | { kind: 'failed'; message: string }

export default function ClaudeCode({ local, active }: { local: boolean; active: boolean }) {
  const connection = useApi<Connection>('/api/claude-connection')
  const [state, setState] = useState<ChangeState>({ kind: 'ready' })

  const change = async (connect: boolean) => {
    setState({ kind: 'saving' })
    try {
      await (connect ? apiPost('/api/claude-connection', {}) : apiDelete('/api/claude-connection'))
      setState({ kind: 'ready' })
      connection.reload()
    } catch (caught) {
      setState({ kind: 'failed', message: errorMessage(caught) })
    }
  }

  const data = connection.data
  if (!active && !data?.connected) return null

  return (
    <>
      <div className="ui-row">
        <span className="ui-row-icon" aria-hidden="true">
          <Check size={20} strokeWidth={1.9} />
        </span>
        <div className="ui-row-main">
          <div className="ui-row-title">Claude Code hooks</div>
          <div className="ui-row-sub">
            {data?.connected
              ? 'Connected · tells Ducorin when Claude needs you'
              : `Not connected (${data?.settingsPath ?? '~/.claude/settings.json'})`}
          </div>
        </div>
        {data?.connected ? (
          local ? (
            <button
              type="button"
              className="health-pill health-pill-ok settings-pill-button"
              disabled={state.kind === 'saving'}
              onClick={() => void change(false)}
              title="Disconnect Claude Code hooks"
            >
              OK
            </button>
          ) : (
            <span className="health-pill health-pill-ok">OK</span>
          )
        ) : local && data ? (
          <button
            type="button"
            className="btn btn-primary btn-sm"
            disabled={state.kind === 'saving'}
            onClick={() => void change(true)}
          >
            {state.kind === 'saving' ? 'Connecting…' : 'Connect'}
          </button>
        ) : (
          <span className="health-pill health-pill-muted">Off</span>
        )}
      </div>
      {data?.error && <p className="form-error settings-row-message">{data.error}</p>}
      {state.kind === 'failed' && <p className="form-error settings-row-message">{state.message}</p>}
    </>
  )
}
