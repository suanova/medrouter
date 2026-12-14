import { api, apiErrorMessage, type ApiEnvelope } from '@/lib/api'

import type { AssistantReply, AssistantStatus } from './types'

function unwrap<T>(envelope: ApiEnvelope<T>): T {
  if (!envelope.success || envelope.data === undefined) {
    throw new Error(envelope.message || 'Request failed')
  }
  return envelope.data
}

export async function fetchAssistantStatus(): Promise<AssistantStatus> {
  const response = await api.get<ApiEnvelope<AssistantStatus>>('/assistant/status')
  return unwrap(response.data)
}

export interface AssistantHistoryTurn {
  role: 'user' | 'assistant'
  content: string
}

export interface AskAssistantInput {
  /** Built-in question: answered from the knowledge base, no model call. */
  topicId?: string
  message?: string
  history?: AssistantHistoryTurn[]
  locale: 'zh' | 'en'
}

export async function askAssistant(input: AskAssistantInput): Promise<AssistantReply> {
  try {
    const response = await api.post<ApiEnvelope<{ reply: AssistantReply }>>('/assistant/chat', {
      topic_id: input.topicId ?? '',
      message: input.message ?? '',
      history: input.history ?? [],
      locale: input.locale,
    })
    return unwrap(response.data).reply
  } catch (error) {
    // The server sends a localized, user-facing reason for limits and bad
    // input; surfacing it beats a generic "something went wrong".
    throw new Error(apiErrorMessage(error) ?? 'The assistant is unavailable right now.')
  }
}