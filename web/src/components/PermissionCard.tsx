import { useState } from 'react'
import { Link } from 'wouter'
import { ApiError, apiPost, errorMessage } from '../api'
import { formatAgo } from '../format'
import type { PermissionRequest } from '../types'

// Long inputs are cut for the phone screen; the full call is in the transcript.
const maxDetailLength = 2000

type Detail = { summary: string; body?: string }

function text(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

function cut(value: string): string {
  return value.length > maxDetailLength ? value.slice(0, maxDetailLength) + '\n…' : value
}

// describe shows what the tool will actually do, so the answer is an informed one.
function describe(request: PermissionRequest): Detail {
  const input = request.toolInput ?? {}
  switch (request.toolName) {
    case 'Bash':
      return { summary: text(input.description) || 'Run a command', body: cut(text(input.command)) }
    case 'Edit':
      return {
        summary: `Edit ${text(input.file_path)}`,
        body: cut(
          text(input.old_string)
            .split('\n')
            .map((line) => '- ' + line)
            .join('\n') +
            '\n' +
            text(input.new_string)
              .split('\n')
              .map((line) => '+ ' + line)
              .join('\n'),
        ),
      }
    case 'Write':
      return { summary: `Write ${text(input.file_path)}`, body: cut(text(input.content)) }
    case 'WebFetch':
      return { summary: 'Fetch a web page', body: text(input.url) }
    case 'ExitPlanMode':
      return { summary: 'Approve the plan and start', body: cut(text(input.plan)) }
    default:
      return { summary: request.toolName, body: cut(JSON.stringify(input, null, 2)) }
  }
}

type SendState = { kind: 'ready' } | { kind: 'sending' } | { kind: 'failed'; message: string }

export default function PermissionCard({ request, showSession }: { request: PermissionRequest; showSession?: boolean }) {
  const [state, setState] = useState<SendState>({ kind: 'ready' })
  const detail = describe(request)

  const answer = async (allow: boolean) => {
    setState({ kind: 'sending' })
    try {
      await apiPost(`/api/permissions/${encodeURIComponent(request.id)}`, { allow })
    } catch (caught) {
      const message = caught instanceof ApiError && caught.status === 410 ? 'Already answered on the Mac.' : errorMessage(caught)
      setState({ kind: 'failed', message })
    }
  }

  return (
    <section className="permission-card">
      <div className="permission-heading">
        <strong>{request.toolName}</strong>
        <span className="hint">
          {request.projectName} · {formatAgo(request.createdAt)}
        </span>
      </div>
      <p className="permission-summary">{detail.summary}</p>
      {detail.body && <pre className="permission-body">{detail.body}</pre>}
      {state.kind === 'failed' && <p className="form-error">{state.message}</p>}
      <div className="permission-actions">
        <button type="button" className="primary-button" disabled={state.kind === 'sending'} onClick={() => answer(true)}>
          Allow
        </button>
        <button type="button" className="secondary-button" disabled={state.kind === 'sending'} onClick={() => answer(false)}>
          Deny
        </button>
        {showSession && (
          <Link className="link-button" href={`/p/${encodeURIComponent(request.project)}/s/${encodeURIComponent(request.session)}`}>
            Open session
          </Link>
        )}
      </div>
    </section>
  )
}
