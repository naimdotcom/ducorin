import type { Hunk, TranscriptItem } from '../types'
import Diff from './Diff'
import { countChanges } from './diffStats'

type Input = Record<string, unknown>

const text = (value: unknown): string => (typeof value === 'string' ? value : '')

function shortPath(path: string): string {
  const parts = path.split('/')
  return parts.length > 3 ? `…/${parts.slice(-3).join('/')}` : path
}

function firstLine(value: string): string {
  const line = value.split('\n')[0]
  return line.length > 120 ? `${line.slice(0, 119)}…` : line
}

// describe turns a tool call into the one-line label shown when collapsed, e.g. "Read …/src/App.tsx".
function describe(name: string, input: Input): { title: string; detail: string } {
  switch (name) {
    case 'Read':
    case 'Write':
    case 'Edit':
    case 'MultiEdit':
    case 'NotebookEdit':
      return { title: name, detail: shortPath(text(input.file_path) || text(input.notebook_path)) }
    case 'Bash':
      return { title: 'Bash', detail: text(input.description) || firstLine(text(input.command)) }
    case 'Grep':
    case 'Glob':
      return { title: name, detail: text(input.pattern) }
    case 'WebSearch':
      return { title: 'Web search', detail: text(input.query) }
    case 'WebFetch':
      return { title: 'Fetch', detail: text(input.url) }
    case 'Agent':
    case 'Task':
      return { title: 'Agent', detail: text(input.description) }
    case 'TodoWrite':
      return { title: 'Todo list', detail: `${Array.isArray(input.todos) ? input.todos.length : 0} items` }
    case 'AskUserQuestion':
      return { title: 'Question', detail: questionTexts(input).join(' · ') }
    case 'ExitPlanMode':
      return { title: 'Plan', detail: 'ready for review' }
  }
  if (name.startsWith('mcp__')) {
    const [, server, tool] = name.split('__')
    return { title: server ?? name, detail: tool ?? '' }
  }
  return { title: name, detail: '' }
}

function questionTexts(input: Input): string[] {
  return Array.isArray(input.questions) ? input.questions.map((question) => text((question as Input).question)) : []
}

export default function ToolCall({ call, result }: { call: TranscriptItem; result?: TranscriptItem }) {
  const name = call.name ?? 'Tool'
  const input = call.input ?? {}
  const { title, detail } = describe(name, input)
  const changes = result?.patch?.length ? countChanges(result.patch) : null
  const state = !result ? 'running' : result.isError ? 'error' : 'done'
  const thinking = name === 'Think'
  const icon = name === 'Read' || name === 'Write' || name === 'Edit' || name === 'MultiEdit' ? '▤' : thinking ? '✦' : '⌕'
  const lineCount = result?.stdout ? result.stdout.split('\n').length : undefined

  return (
    <details className={`tool-call tool-${state}${thinking ? ' tool-thinking' : ''}`}>
      <summary>
        <span className="tool-icon" aria-hidden="true">{icon}</span>
        <span className="tool-title">{thinking ? `Thinking about ${detail || '…'}` : `${title}${detail ? ` ${detail}` : ''}`}</span>
        {lineCount !== undefined && <span className="tool-detail">· {lineCount} lines</span>}
        <span className="tool-chevron" aria-hidden="true">›</span>
        {changes && (
          <span className="tool-changes">
            <span className="added-count">+{changes.added}</span> <span className="removed-count">−{changes.removed}</span>
          </span>
        )}
      </summary>
      <div className="tool-body">
        <ToolBody name={name} input={input} result={result} />
      </div>
    </details>
  )
}

function ToolBody({ name, input, result }: { name: string; input: Input; result?: TranscriptItem }) {
  if (result?.patch?.length) return <Diff hunks={result.patch} />

  switch (name) {
    case 'Write':
      return <Diff hunks={[newFileHunk(text(input.content))]} />
    case 'Bash':
      return (
        <>
          <pre className="code-block command">$ {text(input.command)}</pre>
          <Output result={result} />
        </>
      )
    case 'TodoWrite':
      return <Todos input={input} />
    case 'AskUserQuestion':
      return (
        <>
          {questionTexts(input).map((question) => (
            <p key={question} className="tool-question">
              {question}
            </p>
          ))}
          <Output result={result} />
        </>
      )
    case 'Read':
    case 'Grep':
    case 'Glob':
    case 'WebSearch':
    case 'WebFetch':
      return <Output result={result} />
  }
  return (
    <>
      {Object.keys(input).length > 0 && <pre className="code-block">{JSON.stringify(input, null, 2)}</pre>}
      <Output result={result} />
    </>
  )
}

function Output({ result }: { result?: TranscriptItem }) {
  if (!result) return <p className="hint">Running…</p>
  const output = [result.stdout, result.stderr].filter(Boolean).join('\n') || result.text || ''
  if (!output.trim()) return <p className="hint">No output</p>
  return <pre className={`code-block output${result.isError ? ' output-error' : ''}`}>{output}</pre>
}

function newFileHunk(content: string): Hunk {
  const lines = content.split('\n').map((line) => `+${line}`)
  return { oldStart: 0, oldLines: 0, newStart: 1, newLines: lines.length, lines }
}

type Todo = { content?: string; status?: string; activeForm?: string }

function Todos({ input }: { input: Input }) {
  const todos = (Array.isArray(input.todos) ? input.todos : []) as Todo[]
  const icon = (status?: string) => (status === 'completed' ? '✓' : status === 'in_progress' ? '◐' : '○')
  return (
    <ul className="todo-list">
      {todos.map((todo, index) => (
        <li key={index} className={`todo-${todo.status ?? 'pending'}`}>
          <span className="todo-icon">{icon(todo.status)}</span>
          {todo.content}
        </li>
      ))}
    </ul>
  )
}
