export type Project = {
  id: string
  path: string
  name: string
  lastActive: string
  sessionCount: number
}

export type SessionSummary = {
  id: string
  title: string
  source: string
  lastActive: string
  size: number
}

export type Chip = { tag: string; text: string }

export type Hunk = {
  oldStart: number
  oldLines: number
  newStart: number
  newLines: number
  lines: string[]
}

// One transcript entry from the Go side (internal/sessions/transcript.go); kind says which fields are set.
export type TranscriptItem = {
  kind: 'user' | 'assistant' | 'thinking' | 'tool_use' | 'tool_result' | 'system' | 'divider' | 'raw'
  id: string
  time?: string
  text?: string
  chips?: Chip[]
  model?: string
  durationMs?: number
  name?: string
  input?: Record<string, unknown>
  toolUseId?: string
  isError?: boolean
  patch?: Hunk[]
  stdout?: string
  stderr?: string
  level?: string
  label?: string
  raw?: string
}

export type TranscriptPage = { items: TranscriptItem[]; next: number; size: number }

export type SessionChange = { project: string; session: string }
