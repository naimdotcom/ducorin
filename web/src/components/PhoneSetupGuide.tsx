import { Check } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import type { PhoneSetup } from '../types'
import './phoneSetupGuide.css'

type StepDef = {
  number: number
  title: string
  done: boolean
  current: boolean
  content?: ReactNode
}

// Remembered in this browser only: hiding the guide is a choice about this screen, not the computer.
const hiddenKey = 'ducorin.phoneSetupHidden'

export default function PhoneSetupGuide({ setup }: { setup: PhoneSetup }) {
  const { state, phoneSignedIn, phoneUrl } = setup
  const [hidden, setHidden] = useState(() => localStorage.getItem(hiddenKey) === '1')

  if (hidden || state === 'off' || (state === 'ready' && phoneSignedIn)) {
    return null
  }

  const step1Done = state !== 'notInstalled'
  const step2Done = state === 'noHttps' || state === 'certificatePending' || state === 'ready'
  const step3Done = state === 'certificatePending' || state === 'ready'
  const step4Done = phoneSignedIn
  const step5Done = phoneSignedIn

  const steps: StepDef[] = [
    {
      number: 1,
      title: 'Install Tailscale on this computer',
      done: step1Done,
      current: state === 'notInstalled',
      content: (
        <>
          <p className="phone-setup-step-text">
            Tailscale is a free, private network between your devices. Ducorin uses it so your phone can reach this computer.
          </p>
          <div className="phone-setup-actions">
            <a className="btn btn-primary btn-sm" href="https://tailscale.com/download" target="_blank" rel="noreferrer">
              Download Tailscale
            </a>
          </div>
          <p className="hint phone-setup-note">
            Your computer will ask you to approve it. Ducorin never installs anything itself.
          </p>
        </>
      ),
    },
    {
      number: 2,
      title: 'Open Tailscale and sign in',
      done: step2Done,
      current: state === 'stopped' || state === 'needsLogin',
      content: (
        <p className="phone-setup-step-text">
          {state === 'stopped'
            ? 'Open the Tailscale app and turn it on.'
            : 'Open the Tailscale app and sign in. Any account works: Google, GitHub, Microsoft or Apple.'}
        </p>
      ),
    },
    {
      number: 3,
      title: 'Turn on HTTPS',
      done: step3Done,
      current: state === 'noHttps',
      content: (
        <>
          <p className="phone-setup-step-text">
            In the Tailscale admin page, open DNS, scroll to HTTPS Certificates and click Enable. Your phone only connects over HTTPS.
          </p>
          <div className="phone-setup-actions">
            <a className="btn btn-primary btn-sm" href="https://login.tailscale.com/admin/dns" target="_blank" rel="noreferrer">
              Open Tailscale DNS settings
            </a>
          </div>
        </>
      ),
    },
    {
      number: 4,
      title: 'Install Tailscale on your phone',
      done: step4Done,
      current: (state === 'certificatePending' || state === 'ready') && !phoneSignedIn,
      content: (
        <>
          <p className="phone-setup-step-text">
            Scan this with your phone&apos;s camera, install Tailscale, and sign in with the same account as on this computer.
          </p>
          <div className="phone-setup-qr-wrap">
            <img
              className="phone-setup-qr"
              src="/api/connect/tailscale-qr.png"
              alt="QR code to download Tailscale"
              width={160}
              height={160}
            />
          </div>
          {state === 'certificatePending' && (
            <p className="hint phone-setup-note">
              Getting the HTTPS certificate… this takes up to a minute.
            </p>
          )}
        </>
      ),
    },
    {
      number: 5,
      title: 'Open Ducorin on your phone',
      done: step5Done,
      current: state === 'ready' && !phoneSignedIn,
      content: (
        <>
          <p className="phone-setup-step-text">
            With Tailscale on, scan this to open Ducorin, then sign in with your password and code.
          </p>
          <div className="phone-setup-qr-wrap">
            <img
              className="phone-setup-qr"
              src="/api/connect/qr.png"
              alt="QR code to open Ducorin on your phone"
              width={160}
              height={160}
            />
          </div>
          {phoneUrl && <div className="phone-setup-url">{phoneUrl}</div>}
        </>
      ),
    },
  ]

  return (
    <section className="ui-group phone-setup-card" aria-label="Connect your phone">
      <div className="phone-setup-header">
        <h2 className="phone-setup-title">Connect your phone</h2>
        <p className="hint phone-setup-subtitle">Use Ducorin from your phone, anywhere. About 5 minutes.</p>
        <button
          type="button"
          className="section-label-action phone-setup-hide"
          onClick={() => {
            localStorage.setItem(hiddenKey, '1')
            setHidden(true)
          }}
        >
          Not now
        </button>
      </div>
      <ol className="phone-setup-steps">
        {steps.map((step) => {
          const dimmed = !step.done && !step.current
          return (
            <li
              key={step.number}
              className={`ui-row phone-setup-step${dimmed ? ' is-dim' : ''}`}
            >
              <span
                className={`phone-setup-circle${step.done ? ' is-done' : step.current ? ' is-current' : ''}`}
                aria-hidden="true"
              >
                {step.done ? <Check size={14} strokeWidth={2.8} /> : step.number}
              </span>
              <div className="phone-setup-step-body">
                <div className="phone-setup-step-title">{step.title}</div>
                {step.current && step.content}
              </div>
            </li>
          )
        })}
      </ol>
    </section>
  )
}
