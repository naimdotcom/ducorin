import { ChevronLeft, Code2, ShieldAlert } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useApi } from '../api'
import type { ArtifactSettings } from './artifactHelpers'
import './artifactViewer.css'

type ArtifactContent = {
  name: string
  path: string
  kind: 'md' | 'html'
  content: string
  size: number
  truncated: boolean
}

type Props = {
  path: string
  onClose: () => void
  renderMarkdown: (text: string) => ReactNode
}

export default function ArtifactViewer({ path, onClose, renderMarkdown }: Props) {
  const settings = useApi<ArtifactSettings>('/api/artifacts/settings')
  const artifact = useApi<ArtifactContent>(`/api/artifacts/read?path=${encodeURIComponent(path)}`)
  const [scriptsOverride, setScriptsOverride] = useState<boolean | null>(null)

  const allowScripts = scriptsOverride ?? settings.data?.allowHtmlScripts ?? false
  const data = artifact.data

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [onClose])

  return createPortal(
    <div className="artifact-overlay" role="dialog" aria-modal="true" aria-label={data?.name ?? 'Artifact preview'}>
      <header className="artifact-header">
        <button type="button" className="icon-button" onClick={onClose} aria-label="Close artifact">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </button>
        <div className="artifact-head-main">
          <h2 className="artifact-title truncate">{data?.name ?? path.split('/').pop() ?? 'Artifact'}</h2>
          <div className="artifact-sub truncate">{data?.kind === 'html' ? 'HTML preview (sandboxed)' : 'Markdown artifact'}</div>
        </div>
        {data?.kind === 'html' && (
          <button
            type="button"
            className={`chip chip-sm artifact-scripts-btn${allowScripts ? ' is-active' : ''}`}
            aria-pressed={allowScripts}
            onClick={() => setScriptsOverride(!allowScripts)}
            title="Run scripts inside a sandboxed iframe with no access to Ducorin"
          >
            <Code2 size={14} strokeWidth={1.8} aria-hidden="true" />
            <span>{allowScripts ? 'Scripts on' : 'Scripts off'}</span>
          </button>
        )}
      </header>

      <div className={`artifact-body${data?.kind === 'html' ? ' is-html' : ''}`}>
        {artifact.loading && !data && <p className="hint artifact-pad">Loading artifact…</p>}
        {artifact.error && (
          <div className="artifact-error-box">
            <ShieldAlert size={20} strokeWidth={1.8} aria-hidden="true" />
            <span>{artifact.error.message}</span>
          </div>
        )}
        {data && data.kind === 'md' && (
          <div className="artifact-markdown-wrap">
            {data.truncated && (
              <p className="hint artifact-truncated">File truncated at 512 KB for preview.</p>
            )}
            {renderMarkdown(data.content)}
          </div>
        )}
        {data && data.kind === 'html' && (
          <iframe
            className="artifact-iframe"
            title={data.name}
            sandbox={allowScripts ? 'allow-scripts' : ''}
            srcDoc={data.content}
            referrerPolicy="no-referrer"
          />
        )}
      </div>
    </div>,
    document.body,
  )
}
