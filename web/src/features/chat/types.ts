/** DSH agent types shared by the API client, storage and components. */

export type ChatTaskStatus =
  | 'running'
  | 'completed'
  | 'max-tokens'
  | 'canceled'
  | 'failed'
  | 'timeout'

export interface ChatArtifact {
  key: string
  type: string
  mimeType?: string
  name?: string
  /** Workspace-relative path, used to resolve links in the reply Markdown. */
  path?: string
}

export interface ChatTaskError {
  code?: string
  message?: string
}

export interface ChatQuestionOption {
  label: string
  description?: string
}

export interface ChatQuestion {
  id: string
  question: string
  header?: string
  detail?: string
  options?: ChatQuestionOption[]
  multiSelect?: boolean
}

export interface ChatPendingQuestion {
  callId: string
  questions: ChatQuestion[]
}

export interface ChatQuestionAnswer {
  id: string
  selected: string[]
  custom?: string
}

export interface ChatTask {
  taskId: string
  sessionId: string
  status: ChatTaskStatus | string
  continuation?: boolean
  createdAt?: number
  startedAt?: number | null
  finishedAt?: number | null
  preset?: string
  model?: string
  prompt?: string
  reply?: string
  transcript?: unknown[]
  toolCalls?: unknown[]
  pendingQuestions?: ChatPendingQuestion[]
  artifacts?: ChatArtifact[]
  turnEnd?: string
  error?: ChatTaskError | null
}

export interface ChatAttachment {
  name: string
  path: string
  mimeType?: string
  size?: number
}

export interface ChatUploadSettings {
  enabled: boolean
  max_bytes: number
  max_files: number
  accept: string[]
}

export interface ChatModel {
  id: string
  name: string
}

export interface ChatStatus {
  enabled: boolean
  default_preset: string
  default_model: string
  models: ChatModel[]
  max_prompt_chars: number
  uploads: ChatUploadSettings
}

/** UI state of one turn. The raw dsh status is kept for diagnostics. */
export type ChatTurnState = 'running' | 'done' | 'failed' | 'canceled'

export interface ChatTurn {
  id: string
  prompt: string
  attachments: ChatAttachment[]
  taskId: string
  sessionId: string
  state: ChatTurnState
  rawStatus?: string
  reply: string
  toolCalls: unknown[]
  pendingQuestions?: ChatPendingQuestion[]
  artifacts: ChatArtifact[]
  error?: string
  /** Stable error code the UI can translate; raw text stays in `error`. */
  errorCode?: string
  startedAt: number
  finishedAt?: number
}

export interface ChatConversation {
  id: string
  title: string
  preset: string
  model: string
  sessionId: string
  /** True while sessionId is pre-allocated and no task has used it yet. */
  sessionFresh?: boolean
  turns: ChatTurn[]
  createdAt: number
  updatedAt: number
}
