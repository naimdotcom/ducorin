import { ChevronLeft, ExternalLink, MonitorSmartphone, RefreshCw } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { errorMessage, useApi } from '../api'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import type { Project } from '../types'
import './settings.css'
import './preview.css'

type PreviewPort = {
  port: number
  process: string
  pid: number
  folder: string
}

type PreviewPortsResponse = {
  ports: PreviewPort[]
  origin: string
  problem: string
  listing: boolean
}

function portBelongsToProject(folder: string, projectPath: string): boolean {
  if (!folder || !projectPath) return false
  if (projectPath === '/') return folder.startsWith('/')
  const base = projectPath.endsWith('/') ? projectPath.slice(0, -1) : projectPath
  return folder === base || folder.startsWith(`${base}/`)
}

function findMatchingProject(folder: string, projects: Project[] | undefined): Project | undefined {
  if (!projects || !folder) return undefined
  let best: Project | undefined
  for (const project of projects) {
    if (!portBelongsToProject(folder, project.path)) continue
    if (!best || project.path.length > best.path.length) {
      best = project
    }
  }
  return best
}

function folderBasename(folder: string): string {
  if (!folder) return ''
  const trimmed = folder.endsWith('/') && folder.length > 1 ? folder.slice(0, -1) : folder
  const idx = trimmed.lastIndexOf('/')
  return idx >= 0 ? trimmed.slice(idx + 1) : trimmed
}

export default function Preview({ projectId }: { projectId?: string }) {
  const portsState = useApi<PreviewPortsResponse>('/api/preview/ports')
  const projectsState = useApi<Project[]>('/api/projects')
  const [customPort, setCustomPort] = useState('')

  const projects = projectsState.data
  const currentProject = projectId ? projects?.find((each) => each.id === projectId) : undefined

  const origin = portsState.data?.origin ?? ''
  const problem = portsState.data?.problem ?? ''
  const listing = portsState.data?.listing ?? true
  const allPorts = portsState.data?.ports ?? []
  const canOpen = Boolean(origin)

  const openPort = (port: number) => {
    if (!origin) return
    const url = `${origin}/.ducorin-preview/open?port=${port}`
    window.open(url, '_blank', 'noopener')
  }

  const parsedCustomPort = Number(customPort.trim())
  const isValidCustomPort =
    customPort.trim() !== '' &&
    Number.isInteger(parsedCustomPort) &&
    parsedCustomPort >= 1024 &&
    parsedCustomPort <= 65535

  const onSubmitCustomPort = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!canOpen || !isValidCustomPort) return
    openPort(parsedCustomPort)
  }

  const thisProjectPorts: PreviewPort[] = []
  const otherPorts: PreviewPort[] = []
  if (projectId && currentProject) {
    for (const item of allPorts) {
      if (portBelongsToProject(item.folder, currentProject.path)) {
        thisProjectPorts.push(item)
      } else {
        otherPorts.push(item)
      }
    }
  } else {
    otherPorts.push(...allPorts)
  }

  const renderPortRow = (item: PreviewPort) => {
    const matchedProject = findMatchingProject(item.folder, projects)
    const locationLabel = matchedProject?.name || folderBasename(item.folder)
    const subtitle = [item.process, locationLabel].filter(Boolean).join(' · ')
    return (
      <button
        key={`${item.port}-${item.pid}`}
        type="button"
        className="ui-row ui-row-flush preview-row"
        disabled={!canOpen}
        onClick={() => openPort(item.port)}
      >
        <div className="ui-row-main">
          <div className="ui-row-title preview-port-num">{item.port}</div>
          {subtitle && <div className="ui-row-sub">{subtitle}</div>}
        </div>
        <span className="ui-row-side">
          <ExternalLink size={17} strokeWidth={1.85} aria-hidden="true" />
        </span>
      </button>
    )
  }

  const backHref = projectId ? `/p/${encodeURIComponent(projectId)}` : '/you'
  const backLabel = projectId ? (currentProject?.name ?? 'Chats') : 'You'

  const emptyMessage = !listing
    ? 'This computer cannot list ports; type one below.'
    : 'No dev servers are running. Start one (for example npm run dev), then refresh.'

  return (
    <main className="page preview-page">
      <header className="page-header">
        <IconLink href={backHref} label={backLabel}>
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Preview</h1>
        <button
          type="button"
          className="icon-button"
          onClick={portsState.reload}
          disabled={portsState.loading}
          aria-label="Refresh ports"
          title="Refresh ports"
        >
          <RefreshCw size={18} strokeWidth={1.75} aria-hidden="true" />
        </button>
      </header>

      {portsState.error && (
        <div className="preview-error-box">
          <p className="form-error">{errorMessage(portsState.error)}</p>
        </div>
      )}

      {!portsState.loading && portsState.data && !origin && (
        <div className="preview-error-box">
          <p className="form-error">{problem || 'Preview is not available from this connection.'}</p>
        </div>
      )}

      {portsState.loading && !portsState.data && (
        <p className="hint">Checking running dev servers…</p>
      )}

      {portsState.data && allPorts.length === 0 && (
        <EmptyState
          compact
          icon={<MonitorSmartphone size={28} strokeWidth={1.6} />}
          description={emptyMessage}
        />
      )}

      {projectId && currentProject ? (
        <>
          {thisProjectPorts.length > 0 && (
            <>
              <div className="settings-section-label">This project</div>
              <section className="ui-group" aria-label="This project">
                {thisProjectPorts.map(renderPortRow)}
              </section>
            </>
          )}
          {otherPorts.length > 0 && (
            <>
              <div className="settings-section-label">Other ports</div>
              <section className="ui-group" aria-label="Other ports">
                {otherPorts.map(renderPortRow)}
              </section>
            </>
          )}
        </>
      ) : (
        allPorts.length > 0 && (
          <>
            <div className="settings-section-label">Running dev servers</div>
            <section className="ui-group" aria-label="Running dev servers">
              {allPorts.map(renderPortRow)}
            </section>
          </>
        )
      )}

      <div className="settings-section-label">Open another port</div>
      <section className="ui-group preview-form-group" aria-label="Open another port">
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
        Opens in a new tab. Your Ducorin login is used; the dev server never sees it.
      </p>
    </main>
  )
}
