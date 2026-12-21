export type Project = {
  id: string
  path: string
  name: string
  lastActive: string
  sessionCount: number
  muted?: boolean
  agents: string[]
}

export type SessionSummary = {
  id: string
  title: string
  customTitle?: string
  source: string
  agent: string
  lastActive: string
  size: number
  pinned?: boolean
  archived?: boolean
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

export type SessionStatus = 'working' | 'needs_you' | 'idle'

// A tool call held until someone answers it (internal/hooks/hub.go).
export type PermissionRequest = {
  id: string
  project: string
  session: string
  projectName: string
  sessionTitle?: string
  agent: string
  toolName: string
  toolInput: Record<string, unknown> | null
  suggestions: { label: string }[] // Claude Code's "don't ask again" options, in its order
  draftAnswers?: Record<string, string>
  createdAt: string
}

// The answer to a held request; the server checks it against what was asked.
export type PermissionReply =
  | { choice: 'allow'; answers?: Record<string, string> }
  | { choice: 'allow_always'; suggestion: number }
  | { choice: 'deny'; message?: string }

export type QueueItem = {
  id: string
  text: string
  imageCount?: number
}

export type QueueState = {
  paused: boolean
  items: QueueItem[]
}

export type PhoneSetup = {
  state: 'notInstalled' | 'stopped' | 'needsLogin' | 'noHttps' | 'certificatePending' | 'ready' | 'off'
  problem?: string // one sentence for the current step, already worded for people
  phoneUrl?: string // https address the phone opens, present once ready
  phoneSignedIn: boolean // true once any phone/other device has an active login
}

// Every map is keyed "project/session" (internal/hooks/hub.go Snapshot).
export type Attention = {
  permissions: PermissionRequest[]
  sessions: Record<string, SessionStatus>
  ducorin: Record<string, boolean> // sessions Ducorin runs a Claude process for
  elsewhere: Record<string, string> // use from VS Code or a terminal in the last 10 minutes
  problems: Record<string, string> // why Ducorin's Claude process stopped
  runs: Record<string, Run>
  queues?: Record<string, QueueState>
  updatePending?: boolean // a new version restarts Ducorin once no chat it runs is busy
  phoneSetup?: PhoneSetup // Tailscale and HTTPS readiness for connecting a phone
}

// How Ducorin runs a session; '' means Claude Code's own default (internal/runner/settings.go).
export type RunSettings = { model: string; mode: string; effort: string; agent?: string }

// A session's settings and what Ducorin's Claude process last reported (internal/hooks/hub.go Run).
export type Run = RunSettings & {
  activeModel: string
  contextUsed: number
  contextWindow: number
  preview: string
}

export type SlashCommand = { name: string; description: string; argumentHint: string }

export type ModelOption = {
  value: string
  displayName: string
  description: string
  supportedEffortLevels?: string[]
  supportsAutoMode?: boolean
}

export type Choice = { id: string; label: string; description?: string }

export type ChoiceFeature = { from: 'agent' | 'file'; label?: string; choices?: Choice[] }

// What an agent's add-on file says it can do (internal/agent/manifest.go); a missing feature is off.
export type AgentFeatures = {
  images?: { types?: string[]; maxCount?: number; maxMegabytes?: number }
  stop?: boolean
  fileMentions?: boolean
  outsideSessions?: boolean
  models?: ChoiceFeature
  effort?: ChoiceFeature
  modes?: ChoiceFeature
  commands?: ChoiceFeature
  commitMessages?: boolean
}

export type Agent = {
  id: string
  name: string
  icon?: string
  protocol: 'claude' | 'acp' | 'command'
  features: AgentFeatures
  unavailableFeatures?: string[]
  state: 'ready' | 'off' | 'notInstalled' | 'removed'
  installHelp?: string
  default: boolean
}

// A chat an agent keeps that Ducorin has no copy of; session is set when its copy is behind.
export type OutsideChat = { agent: string; id: string; title: string; updatedAt: string; session?: string }

export type FolderList = { path: string; parent: string; folders: { name: string; path: string }[] }

// What an agent offers in a project folder (internal/agent/agent.go).
export type Capabilities = { commands: SlashCommand[]; models: ModelOption[]; modes?: Choice[] }

export type ImageAttachment = { mediaType: string; data: string }

export type OutgoingMessage = { text: string; images: ImageAttachment[] }

export type RateLimitWindow = { utilization: number; resets_at: string }

export type PlanLimits = {
  subscription_type: string
  rate_limits_available: boolean
  rate_limits: {
    five_hour?: RateLimitWindow
    seven_day?: RateLimitWindow
  }
}

export type UsageTotals = {
  inputTokens: number
  outputTokens: number
  cacheReadTokens: number
  cacheWriteTokens: number
  totalTokens: number
  costUsd: number
  unpricedTokens: number
}

export type DailyUsage = {
  date: string
  inputTokens: number
  outputTokens: number
  cacheReadTokens: number
  cacheWriteTokens: number
  totalTokens: number
  costUsd: number
}

export type ModelUsage = {
  agent?: string
  model: string
  priced: boolean
  inputTokens: number
  outputTokens: number
  cacheReadTokens: number
  cacheWriteTokens: number
  totalTokens: number
  costUsd: number
}

export type AgentUsage = {
  agent: string
  inputTokens: number
  outputTokens: number
  cacheReadTokens: number
  cacheWriteTokens: number
  totalTokens: number
  costUsd: number
  unpricedTokens: number
}

export type CodexRateLimitWindow = {
  usedPercent: number
  windowMinutes: number
  resetsAt?: string
}

export type CodexRateLimits = {
  planType?: string
  primary?: CodexRateLimitWindow
  secondary?: CodexRateLimitWindow
  updatedAt?: string
}

export type AgentPlanLimit = {
  agent: string
  name: string
  available: boolean
  planLimits?: PlanLimits
  codexLimits?: CodexRateLimits
  error?: string
}

export type ProjectUsage = {
  id: string
  name: string
  agents?: string[]
  inputTokens: number
  outputTokens: number
  cacheReadTokens: number
  cacheWriteTokens: number
  totalTokens: number
  costUsd: number
}

export type UsageReport = {
  agent?: string
  agents?: AgentUsage[]
  pricesUpdatedAt?: string
  planLimits?: PlanLimits
  limitsError?: string
  planMonthlyUsd?: number
  dailyLimitUsd?: number
  agentLimits?: AgentPlanLimit[]
  today: UsageTotals
  last7Days: UsageTotals
  last30Days: UsageTotals
  allTime: UsageTotals
  daily: DailyUsage[]
  models: ModelUsage[]
  projects: ProjectUsage[]
}

export type GitFileStatus = {
  path: string
  oldPath?: string
  status: string
  staged: boolean
  unstaged: boolean
  added: number
  removed: number
  binary?: boolean
}

export type GitRepoStatus = {
  name: string
  branch: string
  ahead: number
  behind: number
  upstream: string
  hasRemote: boolean
  stashCount: number
  files: GitFileStatus[]
}

export type GitStatus = {
  repos: GitRepoStatus[]
}

export type GitFileDiff = {
  path: string
  status: string
  hunks?: Hunk[]
  summary?: string
  binary?: boolean
  tooLarge?: boolean
  added: number
  removed: number
}

export type GitOutputResult = {
  output: string
}

export type GitMessageResult = {
  message: string
}

export type CommitMessageSettings = {
  agent: string
  model: string
}

export type GitBranch = {
  name: string
  current: boolean
  upstream: string
  ahead: number
  behind: number
  subject: string
  date: string
}

export type GitRemoteBranch = {
  name: string
}

export type GitBranchesResponse = {
  current: string
  detached: boolean
  local: GitBranch[]
  remote: GitRemoteBranch[]
}

export type GitRef = {
  name: string
  kind: 'head' | 'branch' | 'remote' | 'tag'
}

export type GitCommit = {
  hash: string
  shortHash: string
  parents: string[]
  refs: GitRef[]
  author: string
  date: string
  subject: string
}

export type GitLogResponse = {
  commits: GitCommit[]
  hasMore: boolean
}

export type GitCommitFile = {
  path: string
  status: string
  added: number
  removed: number
  binary?: boolean
}

export type DiagnosticCheckSummary = {
  id: string
  status: 'ok' | 'warning' | 'problem'
}

export type DiagnosticsSummary = {
  hostname: string
  checks: DiagnosticCheckSummary[]
}

export type GitCommitDetail = {
  hash: string
  subject: string
  body: string
  author: string
  date: string
  parents: string[]
  files: GitCommitFile[]
}

export type Schedule = {
  id: number
  project: string
  name: string
  description: string
  cron: string
  agent: string
  model: string
  mode: string
  prompt: string
  newChatEachRun: boolean
  chatId: string
  source: 'app' | 'file'
  approved: boolean
  enabled: boolean
  lastRunAt?: string
  lastResult: string
  createdAt: string
  nextRunAt?: string
}

export type ScheduleInput = {
  name: string
  description: string
  cron: string
  agent: string
  model: string
  mode: string
  prompt: string
  newChatEachRun: boolean
  enabled?: boolean
}
