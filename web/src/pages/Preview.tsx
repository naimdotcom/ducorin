import { ChevronLeft } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { errorMessage, useApi } from '../api'
import IconLink from '../components/IconLink'
import type { Project } from '../types'
import './settings.css'
import './preview.css'

type PreviewStatus = {
  origin: string
  problem: string
}

export default function Preview({ projectId }: { projectId?: string }) {
  const statusState = useApi<PreviewStatus>('/api/preview')
  const projectsState = useApi<Project[]>('/api/projects')
  const [customPort, setCustomPort] = useState('')

  const currentProject = projectId ? projectsState.data?.find((each) => each.id === projectId) : undefined

  const origin = statusState.data?.origin ?? ''
  const problem = statusState.data?.problem ?? ''
  const canOpen = Boolean(origin)

  const parsedCustomPort = Number(customPort.trim())
  const isValidCustomPort =
    customPort.trim() !== '' &&
    Number.isInteger(parsedCustomPort) &&
    parsedCustomPort >= 1024 &&
    parsedCustomPort <= 65535

  const onSubmitCustomPort = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!canOpen || !isValidCustomPort) return
    window.open(`${origin}/.ducorin-preview/open?port=${parsedCustomPort}`, '_blank', 'noopener')
  }

  const backHref = projectId ? `/p/${encodeURIComponent(projectId)}` : '/you'
  const backLabel = projectId ? (currentProject?.name ?? 'Chats') : 'You'

  return (
    <main className="page preview-page">
      <header className="page-header">
        <IconLink href={backHref} label={backLabel}>
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Preview</h1>
      </header>

      {statusState.error && (
        <div className="preview-error-box">
          <p className="form-error">{errorMessage(statusState.error)}</p>
        </div>
      )}

      {!statusState.loading && statusState.data && !origin && (
        <div className="preview-error-box">
          <p className="form-error">{problem || 'Preview is not available from this connection.'}</p>
        </div>
      )}

      <div className="settings-section-label">Dev server port</div>
      <section className="ui-group preview-form-group" aria-label="Dev server port">
        <form className="preview-form" onSubmit={onSubmitCustomPort}>
          <input
            type="number"
            className="preview-port-input"
            min={1024}
            max={65535}
            inputMode="numeric"
            placeholder="3000"
            aria-label="Port number"
            value={customPort}
            onChange={(event) => setCustomPort(event.target.value)}
            disabled={!canOpen}
          />
          <button type="submit" className="btn btn-primary" disabled={!canOpen || !isValidCustomPort}>
            Open
          </button>
        </form>
      </section>

      <p className="hint preview-hint">
        Type the port your dev server runs on (for example 5173 or 3000). It opens in a new tab. Your
        Ducorin login is used; the dev server never sees it.
      </p>
    </main>
  )
}
