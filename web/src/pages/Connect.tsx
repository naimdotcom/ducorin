import { Check, ChevronLeft, Copy } from 'lucide-react'
import { useState } from 'react'
import { useApi } from '../api'
import IconLink from '../components/IconLink'
import './connect.css'

function renderProblem(text: string) {
  const match = text.match(/(https?:\/\/)?tailscale\.com\/download/)
  if (!match || match.index === undefined) return text
  const before = text.slice(0, match.index)
  const matched = match[0]
  const after = text.slice(match.index + matched.length)
  return (
    <>
      {before}
      <a href="https://tailscale.com/download" target="_blank" rel="noreferrer">
        {matched}
      </a>
      {after}
    </>
  )
}

export default function Connect() {
  const connect = useApi<{ phoneUrl: string; problem: string }>('/api/connect')
  const [copied, setCopied] = useState(false)

  const copyLink = async () => {
    if (!connect.data?.phoneUrl) return
    await navigator.clipboard.writeText(connect.data.phoneUrl)
    setCopied(true)
  }

  return (
    <main className="page connect-page">
      <header className="page-header connect-header">
        <IconLink href="/you" label="You">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Connect phone</h1>
      </header>

      {connect.loading && <p className="hint connect-status">Loading pairing code…</p>}

      {!connect.loading && !connect.data?.phoneUrl && (
        <div className="connect-error-box">
          <p className="form-error">
            {connect.error
              ? 'Only available on the computer running Ducorin.'
              : renderProblem(connect.data?.problem || 'Tailscale is not connected on this computer.')}
          </p>
        </div>
      )}

      {connect.data?.phoneUrl && (
        <div className="connect-content">
          <div className="connect-qr-frame">
            <img className="connect-qr" src="/api/connect/qr.png" alt={`QR code for ${connect.data.phoneUrl}`} />
          </div>

          <h2 className="connect-title">Scan with your phone camera</h2>
          <p className="connect-subtitle">Phone must be on the same Tailscale network.</p>

          <code className="connect-url">{connect.data.phoneUrl}</code>

          <button type="button" className="btn btn-secondary connect-copy-btn" onClick={() => void copyLink()}>
            {copied ? <Check size={16} strokeWidth={2.2} aria-hidden="true" /> : <Copy size={16} strokeWidth={1.8} aria-hidden="true" />}
            <span>{copied ? 'Link copied' : 'Copy link'}</span>
          </button>

          <section className="ui-group connect-steps" aria-label="Setup steps">
            <div className="ui-row ui-row-flush connect-step">
              <span className="connect-step-num" aria-hidden="true">1</span>
              <span className="ui-row-sub connect-step-text">Install Tailscale on your phone and sign in</span>
            </div>
            <div className="ui-row ui-row-flush connect-step">
              <span className="connect-step-num" aria-hidden="true">2</span>
              <span className="ui-row-sub connect-step-text">Scan this QR code with the camera</span>
            </div>
            <div className="ui-row ui-row-flush connect-step">
              <span className="connect-step-num" aria-hidden="true">3</span>
              <span className="ui-row-sub connect-step-text">Tap Add to Home Screen</span>
            </div>
          </section>
        </div>
      )}
    </main>
  )
}
