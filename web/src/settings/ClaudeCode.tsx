import { useState } from 'react'
import { apiDelete, apiPost, errorMessage, useApi } from '../api'

type Connection = { connected: boolean; settingsPath: string; error?: string }

type ChangeState = { kind: 'ready' } | { kind: 'saving' } | { kind: 'failed'; message: string }

export default function ClaudeCode({ local }: { local: boolean }) {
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
  return (
    <section className="card">
      <h2>Claude Code</h2>
      {data?.connected ? (
        <p className="hint">
          <span className="status-dot status-ok" /> Connected: Claude Code tells Tether when it needs you, works or finishes.
        </p>
      ) : (
        <p className="hint">
          Not connected. Connecting adds Tether to the hooks in <code>{data?.settingsPath ?? '~/.claude/settings.json'}</code> (a
          backup is saved next to it first). Sessions already open usually pick it up within seconds; if not, restart them.
        </p>
      )}
      {data?.error && <p className="form-error">{data.error}</p>}
      {state.kind === 'failed' && <p className="form-error">{state.message}</p>}
      {local ? (
        data && (
          <button type="button" className={data.connected ? 'secondary-button' : 'primary-button'} disabled={state.kind === 'saving'} onClick={() => change(!data.connected)}>
            {data.connected ? 'Disconnect' : 'Connect Claude Code'}
          </button>
        )
      ) : (
        <p className="hint">This can only be changed on your computer.</p>
      )}
    </section>
  )
}
