import { useState } from 'react'
import { apiDelete, apiPost, errorMessage, useApi } from '../api'

type Connection = { connected: boolean; settingsPath: string; error?: string }

type ChangeState = { kind: 'ready' } | { kind: 'saving' } | { kind: 'failed'; message: string }

// With Claude Code off the hooks stay listed while connected, so they can still be disconnected.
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
    <section className="settings-card">
      <div className="settings-row">
        <div className="settings-row-main">
          <div className="settings-row-title">Claude Code hooks</div>
          <div className="settings-row-sub">
            {data?.connected
              ? 'Connected · tells Tether when Claude needs you'
              : `Not connected (${data?.settingsPath ?? '~/.claude/settings.json'})`}
          </div>
        </div>
        {data?.connected ? (
          local ? (
            <button
              type="button"
              className="settings-pill settings-pill-ok"
              disabled={state.kind === 'saving'}
              onClick={() => change(false)}
              title="Disconnect Claude Code hooks"
            >
              OK
            </button>
          ) : (
            <span className="settings-pill settings-pill-ok">OK</span>
          )
        ) : local && data ? (
          <button
            type="button"
            className="settings-pill settings-pill-action"
            disabled={state.kind === 'saving'}
            onClick={() => change(true)}
          >
            {state.kind === 'saving' ? 'Connecting…' : 'Connect'}
          </button>
        ) : (
          <span className="settings-pill settings-pill-off">Off</span>
        )}
      </div>
      {data?.error && <p className="form-error settings-row-message">{data.error}</p>}
      {state.kind === 'failed' && <p className="form-error settings-row-message">{state.message}</p>}
    </section>
  )
}
