import { ChevronRight, Sparkles } from 'lucide-react'
import { useMemo, useState } from 'react'
import type { TranscriptItem } from '../types'
import Markdown from './Markdown'
import ToolCall from './ToolCall'

// Long sessions render their most recent part first; older items come in steps so phones stay fast.
const pageSize = 150

const chipLabels: Record<string, string> = {
  ide_opened_file: 'Opened file',
  ide_selection: 'Selection',
  'system-reminder': 'System reminder',
  'command-name': 'Command',
  'command-message': 'Command message',
  'command-args': 'Command arguments',
  'local-command-stdout': 'Command output',
  'local-command-stderr': 'Command error',
  'local-command-caveat': 'Note',
  'task-notification': 'Task update',
  browser_instruction: 'Browser instructions',
  image: 'Image',
}

export default function Transcript({ items }: { items: TranscriptItem[] }) {
  const [visibleCount, setVisibleCount] = useState(pageSize)

  // Tool results arrive as separate items; attach each to its call and hide it from the list.
  const { shown, results } = useMemo(() => {
    const resultsById = new Map<string, TranscriptItem>()
    const visible: TranscriptItem[] = []
    for (const item of items) {
      if (item.kind === 'tool_result' && item.toolUseId) resultsById.set(item.toolUseId, item)
      else visible.push(item)
    }
    return { shown: visible, results: resultsById }
  }, [items])

  const hidden = Math.max(0, shown.length - visibleCount)
  return (
    <div className="transcript">
      {hidden > 0 && (
        <button type="button" className="secondary-button show-earlier" onClick={() => setVisibleCount(visibleCount + pageSize)}>
          Show {Math.min(pageSize, hidden)} earlier ({hidden} hidden)
        </button>
      )}
      {shown.slice(hidden).map((item) => (
        <Entry key={item.id} item={item} result={item.toolUseId ? results.get(item.toolUseId) : undefined} />
      ))}
    </div>
  )
}

function Entry({ item, result }: { item: TranscriptItem; result?: TranscriptItem }) {
  switch (item.kind) {
    case 'user':
      return <UserMessage item={item} />
    case 'assistant':
      return <div className="assistant-message"><Markdown text={item.text ?? ''} /></div>
    case 'thinking': {
      const seconds = item.durationMs ? `${Math.max(1, Math.round(item.durationMs / 1000))}s` : ''
      const label = seconds ? `Thought for ${seconds}` : 'Thought'
      if (!item.text) {
        return (
          <div className="thinking thinking-static">
            <Sparkles size={14} strokeWidth={1.8} className="thinking-icon" aria-hidden="true" />
            <span>{label}</span>
          </div>
        )
      }
      return (
        <details className="thinking">
          <summary>
            <Sparkles size={14} strokeWidth={1.8} className="thinking-icon" aria-hidden="true" />
            <span>{label}</span>
            <ChevronRight size={14} strokeWidth={2} className="thinking-chevron" aria-hidden="true" />
          </summary>
          <div className="thinking-text">{item.text}</div>
        </details>
      )
    }
    case 'tool_use':
      return <ToolCall call={item} result={result} />
    case 'system':
      return <div className={`system-note system-${item.level ?? 'info'}`}>{item.text}</div>
    case 'divider':
      return <div className="divider">{item.text}</div>
    default:
      return (
        <details className="raw-item">
          <summary>Unrecognised entry: {item.label ?? item.kind}</summary>
          <pre>{item.raw}</pre>
        </details>
      )
  }
}

const interruptedPrefix = '[Request interrupted by user'

// Slash commands arrive as three tags (name, message, args); they read best as one "/name args" line.
const commandTags = new Set(['command-name', 'command-message', 'command-args'])

function UserMessage({ item }: { item: TranscriptItem }) {
  const chips = item.chips ?? []
  if (!chips.length && item.text?.startsWith(interruptedPrefix)) {
    return <div className="system-note">Interrupted by user</div>
  }
  const commandName = chips.find((chip) => chip.tag === 'command-name')?.text
  const commandArgs = chips.find((chip) => chip.tag === 'command-args')?.text
  const otherChips = commandName ? chips.filter((chip) => !commandTags.has(chip.tag)) : chips
  const command = commandName ? `${commandName.startsWith('/') ? '' : '/'}${commandName} ${commandArgs ?? ''}`.trim() : ''
  const selectedLines = otherChips.find((chip) => chip.tag === 'ide_selection')
  const contextChips = selectedLines ? otherChips.filter((chip) => chip !== selectedLines) : otherChips

  return (
    <div className="user-entry">
      {selectedLines && <div className="selected-lines-chip">{selectedLines.text}</div>}
      {contextChips.length > 0 && (
        <div className="chips">
          {contextChips.map((chip, index) => (
            <details key={index} className="chip">
              <summary>{chipLabels[chip.tag] ?? chip.tag}</summary>
              <pre>{chip.text}</pre>
            </details>
          ))}
        </div>
      )}
      {command && <code className="user-command">{command}</code>}
      {item.text && <div className="user-message"><div className="user-text">{item.text}</div></div>}
    </div>
  )
}
