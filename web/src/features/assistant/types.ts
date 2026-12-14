// Shapes returned by /assistant/*. The server owns the labels for both
// languages so this file stays free of duplicated copy.

export interface AssistantLink {
  path: string
  label_en: string
  label_zh: string
}

export interface AssistantSuggestion {
  topic_id: string
  question_en: string
  question_zh: string
}

export interface AssistantReply {
  answer: string
  links?: AssistantLink[] | null
  suggestions?: AssistantSuggestion[] | null
  /** "guide" | "model" | "fallback" | "refusal" */
  source: string
}

export interface AssistantStatus {
  enabled: boolean
  model?: boolean
  suggestions?: AssistantSuggestion[]
}

/** One rendered bubble. `pending` drives the typing indicator. */
export interface AssistantMessage {
  id: string
  role: 'user' | 'assistant' | 'notice'
  content: string
  links?: AssistantLink[]
  suggestions?: AssistantSuggestion[]
  pending?: boolean
  /** Set when the answer came back as a refusal, so the UI can title it. */
  refusal?: boolean
}