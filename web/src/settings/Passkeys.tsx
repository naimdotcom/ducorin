import { useState, type FormEvent } from 'react'
import { apiDelete, errorMessage, useApi } from '../api'
import CodeBoxes from '../components/CodeBoxes'
import { formatAgo } from '../format'
import { addPasskey, passkeysSupported } from '../passkeys'

type Passkey = { id: number; name: string; createdAt: string; lastUsedAt?: string }
type PasskeyList = { passkeys: Passkey[]; available: boolean }

type Status =
  | { kind: 'idle' }
  | { kind: 'adding' }
  | { kind: 'saving' }
  | { kind: 'removing'; id: number }
  | { kind: 'done'; message: string }
  | { kind: 'error'; message: string }

function defaultName(): string {
  const agent = navigator.userAgent
  if (/iPhone/.test(agent)) return 'iPhone'
  if (/iPad/.test(agent)) return 'iPad'
  if (/Android/.test(agent)) return 'Android phone'
  if (/Mac/.test(agent)) return 'Mac'
  return 'This device'
}

export default function Passkeys() {
  const list = useApi<PasskeyList>('/api/auth/passkeys')
  const [status, setStatus] = useState<Status>({ kind: 'idle' })
  const [name, setName] = useState(defaultName)
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')

  const passkeys = list.data?.passkeys ?? []
  const supported = passkeysSupported() && (list.data?.available ?? false)
  const busy = status.kind === 'saving' || status.kind === 'removing'

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    if (!password || code.length !== 6 || busy) return
    setStatus({ kind: 'saving' })
    try {
      await addPasskey(name.trim(), password, code)
      setPassword('')
      setCode('')
      setStatus({ kind: 'done', message: 'Passkey added. Next time, tap "Sign in with passkey".' })
      list.reload()
    } catch (caught) {
      setCode('')
      setStatus({ kind: 'error', message: errorMessage(caught) })
    }
  }

  const remove = async (passkey: Passkey) => {
    setStatus({ kind: 'removing', id: passkey.id })
    try {
      await apiDelete(`/api/auth/passkeys/${passkey.id}`)
      setStatus({ kind: 'done', message: `Removed ${passkey.name}.` })
      list.reload()
    } catch (caught) {
      setStatus({ kind: 'error', message: errorMessage(caught) })
    }
  }

  return (
    <section className="ui-group">
      {passkeys.map((passkey) => (
        <div key={passkey.id} className="ui-row ui-row-no-icon">
          <div className="ui-row-main">
            <div className="ui-row-title">{passkey.name}</div>
            <div className="ui-row-sub">
              Added {formatAgo(passkey.createdAt)}
              {passkey.lastUsedAt ? ` · used ${formatAgo(passkey.lastUsedAt)}` : ' · not used yet'}
            </div>
          </div>
          <button
            type="button"
            className="btn btn-secondary btn-sm"
            disabled={busy}
            onClick={() => void remove(passkey)}
          >
            {status.kind === 'removing' && status.id === passkey.id ? 'Removing…' : 'Remove'}
          </button>
        </div>
      ))}

      {passkeys.length === 0 && (
        <p className="hint settings-row-message">
          Sign in with Face ID, a fingerprint or your phone&apos;s screen lock instead of typing your password and code.
        </p>
      )}

      {!supported && (
        <p className="hint settings-row-message">
          To add a passkey, open Ducorin on your phone at its https address from the Connect page.
        </p>
      )}

      {supported && status.kind !== 'adding' && status.kind !== 'saving' && (
        <div className="settings-group-footer">
          <button type="button" className="btn btn-secondary btn-block" onClick={() => setStatus({ kind: 'adding' })}>
            Add a passkey on this device
          </button>
        </div>
      )}

      {supported && (status.kind === 'adding' || status.kind === 'saving') && (
        <form className="settings-form settings-group-footer" onSubmit={(event) => void onSubmit(event)}>
          <p className="hint">Confirm it&apos;s you with your password and a code first.</p>
          <input
            className="settings-input"
            type="text"
            placeholder="Name, such as My phone"
            value={name}
            maxLength={60}
            onChange={(event) => setName(event.target.value)}
            disabled={busy}
          />
          <input
            className="settings-input"
            type="password"
            autoComplete="current-password"
            placeholder="Password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            disabled={busy}
            autoFocus
          />
          <CodeBoxes value={code} onChange={setCode} length={6} disabled={busy} label="Authenticator code" />
          <button type="submit" className="btn btn-primary btn-block" disabled={busy || !password || code.length !== 6}>
            {status.kind === 'saving' ? 'Waiting for your device…' : 'Continue'}
          </button>
          <button
            type="button"
            className="btn btn-secondary btn-block"
            disabled={busy}
            onClick={() => {
              setStatus({ kind: 'idle' })
              setPassword('')
              setCode('')
            }}
          >
            Cancel
          </button>
        </form>
      )}

      {status.kind === 'done' && <p className="form-success settings-row-message">{status.message}</p>}
      {status.kind === 'error' && <p className="form-error settings-row-message">{status.message}</p>}
      {list.error && <p className="form-error settings-row-message">{list.error.message}</p>}
    </section>
  )
}
