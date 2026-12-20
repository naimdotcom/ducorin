import { ChevronLeft } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { apiDelete, apiPost, apiPut, errorMessage, useApi } from '../api'
import IconLink from '../components/IconLink'
import type { Project } from '../types'
import { SwitchRow } from './Switch'
import '../pages/settings.css'
import './autoRules.css'

type PermissionRule = {
  id: number
  project: string
  tool: string
  pattern: string
  createdAt: string
}

type PermissionRulesResponse = {
  enabled: boolean
  rules: PermissionRule[]
}

type ActionState =
  | { kind: 'idle' }
  | { kind: 'toggling' }
  | { kind: 'deleting'; id: number }
  | { kind: 'adding' }
  | { kind: 'error'; scope: 'toggle' | 'list' | 'add'; message: string }

const toolOptions = ['Bash', 'Edit', 'Write', 'Read', 'Glob', 'Grep', 'WebFetch', 'WebSearch'] as const
const otherToolValue = '__other__'

export default function AutoRules() {
  const rulesApi = useApi<PermissionRulesResponse>('/api/permission-rules')
  const projectsApi = useApi<Project[]>('/api/projects')

  const [status, setStatus] = useState<ActionState>({ kind: 'idle' })
  const [project, setProject] = useState('')
  const [tool, setTool] = useState<string>('Bash')
  const [customTool, setCustomTool] = useState('')
  const [pattern, setPattern] = useState('')

  const enabled = rulesApi.data?.enabled ?? false
  const rules = rulesApi.data?.rules ?? []
  const projects = projectsApi.data ?? []

  const projectName = (projectId: string) => {
    if (projectId === '') return 'All projects'
    return projects.find((p) => p.id === projectId)?.name ?? projectId
  }

  const toggleEnabled = async (next: boolean) => {
    setStatus({ kind: 'toggling' })
    try {
      await apiPut<{ enabled: boolean }>('/api/permission-rules/enabled', { enabled: next })
      setStatus({ kind: 'idle' })
      rulesApi.reload()
    } catch (caught) {
      setStatus({ kind: 'error', scope: 'toggle', message: errorMessage(caught) })
    }
  }

  const deleteRule = async (id: number) => {
    setStatus({ kind: 'deleting', id })
    try {
      await apiDelete(`/api/permission-rules/${id}`)
      setStatus({ kind: 'idle' })
      rulesApi.reload()
    } catch (caught) {
      setStatus({ kind: 'error', scope: 'list', message: errorMessage(caught) })
    }
  }

  const addRule = async (event: FormEvent) => {
    event.preventDefault()
    const resolvedTool = tool === otherToolValue ? customTool.trim() : tool
    const resolvedPattern = resolvedTool === 'Bash' ? pattern.trim() : ''
    setStatus({ kind: 'adding' })
    try {
      await apiPost<PermissionRule>('/api/permission-rules', {
        project,
        tool: resolvedTool,
        pattern: resolvedPattern,
      })
      setPattern('')
      if (tool === otherToolValue) setCustomTool('')
      setStatus({ kind: 'idle' })
      rulesApi.reload()
    } catch (caught) {
      setStatus({ kind: 'error', scope: 'add', message: errorMessage(caught) })
    }
  }

  const busy = status.kind === 'toggling' || status.kind === 'deleting' || status.kind === 'adding'

  return (
    <main className="page settings-page">
      <header className="page-header">
        <IconLink href="/settings" label="Settings">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Auto-rules</h1>
      </header>

      <p className="auto-rules-intro">
        A rule allows one tool, and for commands only commands that start with the words you give.
        Commands that chain other commands, use sudo, delete files or download scripts are never
        allowed by a rule. Questions and plans always need you.
      </p>

      <section className="ui-group" aria-label="Auto-rules master switch">
        <SwitchRow
          title="Answer by rules"
          subtitle="Off by default. When on, matching requests are allowed without notifying you."
          checked={enabled}
          disabled={busy || !rulesApi.data}
          onChange={(next) => void toggleEnabled(next)}
        />
      </section>
      {status.kind === 'error' && status.scope === 'toggle' && (
        <p className="form-error settings-row-message">{status.message}</p>
      )}

      <div className="settings-section-label">Rules</div>
      <section className="ui-group" aria-label="Saved auto-rules">
        {rulesApi.loading && !rulesApi.data && (
          <div className="ui-row ui-row-flush">
            <span className="ui-row-sub">Loading rules…</span>
          </div>
        )}
        {rulesApi.data && rules.length === 0 && (
          <div className="ui-row ui-row-flush">
            <span className="ui-row-sub">No rules yet.</span>
          </div>
        )}
        {rules.map((rule) => (
          <div key={rule.id} className="ui-row ui-row-flush">
            <div className="ui-row-main">
              <div className="ui-row-title">
                {rule.tool}
                {rule.pattern && (
                  <>
                    {' '}
                    <code className="auto-rules-pattern">{rule.pattern}</code>
                  </>
                )}
              </div>
              <div className="ui-row-sub settings-wrap-sub">{projectName(rule.project)}</div>
            </div>
            <button
              type="button"
              className="btn btn-danger btn-sm"
              disabled={busy}
              onClick={() => void deleteRule(rule.id)}
            >
              {status.kind === 'deleting' && status.id === rule.id ? 'Deleting…' : 'Delete'}
            </button>
          </div>
        ))}
      </section>
      {(rulesApi.error || (status.kind === 'error' && status.scope === 'list')) && (
        <p className="form-error settings-row-message">
          {status.kind === 'error' && status.scope === 'list' ? status.message : rulesApi.error?.message}
        </p>
      )}

      <div className="settings-section-label">Add rule</div>
      <section className="ui-group settings-form-card" aria-label="Add auto-rule">
        <form className="settings-form" onSubmit={(event) => void addRule(event)}>
          <label className="auto-rules-field">
            <span className="auto-rules-field-label">Project</span>
            <select
              className="settings-input"
              value={project}
              disabled={busy}
              onChange={(event) => setProject(event.target.value)}
            >
              <option value="">All projects</option>
              {projects.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
          </label>

          <label className="auto-rules-field">
            <span className="auto-rules-field-label">Tool</span>
            <select
              className="settings-input"
              value={tool}
              disabled={busy}
              onChange={(event) => setTool(event.target.value)}
            >
              {toolOptions.map((option) => (
                <option key={option} value={option}>
                  {option}
                </option>
              ))}
              <option value={otherToolValue}>Other…</option>
            </select>
          </label>

          {tool === otherToolValue && (
            <label className="auto-rules-field">
              <span className="auto-rules-field-label">Tool name</span>
              <input
                type="text"
                className="settings-input"
                placeholder="Tool name"
                value={customTool}
                disabled={busy}
                onChange={(event) => setCustomTool(event.target.value)}
              />
            </label>
          )}

          {tool === 'Bash' && (
            <label className="auto-rules-field">
              <span className="auto-rules-field-label">Command starts with</span>
              <input
                type="text"
                className="settings-input"
                placeholder="npm test"
                value={pattern}
                disabled={busy}
                onChange={(event) => setPattern(event.target.value)}
              />
            </label>
          )}

          <button type="submit" className="btn btn-primary btn-block" disabled={busy}>
            {status.kind === 'adding' ? 'Adding…' : 'Add rule'}
          </button>
        </form>
      </section>
      {status.kind === 'error' && status.scope === 'add' && (
        <p className="form-error settings-row-message">{status.message}</p>
      )}
    </main>
  )
}
