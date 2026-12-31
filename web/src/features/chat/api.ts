import { api, type ApiEnvelope } from '@/lib/api'
import { withApiBase } from '@/lib/base-path'

import type { ChatAttachment, ChatQuestionAnswer, ChatStatus, ChatTask } from './types'

function unwrap<T>(envelope: ApiEnvelope<T>): T {
  if (!envelope.success || envelope.data === undefined) {
    throw new Error(envelope.message || 'Request failed')
  }
  return envelope.data
}

export async function fetchChatStatus(basePath = '/chat'): Promise<ChatStatus> {
  const response = await api.get<ApiEnvelope<ChatStatus>>(`${basePath}/status`)
  return unwrap(response.data)
}

export interface SubmitTurnInput {
  prompt: string
  sessionId?: string
  /** Create a new session using the supplied client-generated sessionId. */
  newSession?: boolean
  /** Copy attachments from a previous session into the new session directory. */
  transferAttachments?: boolean
  preset?: string
  model?: string
  attachments?: ChatAttachment[]
}

export async function submitTurn(input: SubmitTurnInput, basePath = '/chat'): Promise<ChatTask> {
  const response = await api.post<ApiEnvelope<{ task: ChatTask }>>(`${basePath}/tasks`, input)
  return unwrap(response.data).task
}

export async function fetchTurn(taskId: string, basePath = '/chat'): Promise<ChatTask> {
  const response = await api.get<ApiEnvelope<{ task: ChatTask }>>(
    `${basePath}/tasks/${encodeURIComponent(taskId)}`
  )
  return unwrap(response.data).task
}

export async function cancelTurn(taskId: string, basePath = '/chat'): Promise<void> {
  await api.delete(`${basePath}/tasks/${encodeURIComponent(taskId)}`)
}

export async function uploadAttachment(
  file: File,
  basePath = '/chat',
  relativePath?: string,
  sessionId?: string
): Promise<ChatAttachment> {
  const form = new FormData()
  if (relativePath) {
    form.append('path', relativePath)
  }
  if (sessionId) {
    form.append('sessionId', sessionId)
  }
  form.append('file', file)
  // No explicit Content-Type: the browser must add the multipart boundary.
  // The shared client defaults to application/json. Axios turns a FormData
  // body into JSON when that header is present, so clear it for this request
  // and let the browser add the multipart boundary.
  const response = await api.post<ApiEnvelope<{ attachment: ChatAttachment }>>(
    `${basePath}/uploads`,
    form,
    { headers: { 'Content-Type': null } }
  )
  return unwrap(response.data).attachment
}

export async function answerQuestion(
  taskId: string,
  callId: string,
  answers: ChatQuestionAnswer[],
  basePath = '/chat'
): Promise<void> {
  const response = await api.post<ApiEnvelope<unknown>>(
    `${basePath}/tasks/${encodeURIComponent(taskId)}/questions/${encodeURIComponent(callId)}/answer`,
    { callId, answers }
  )
  unwrap(response.data)
}

/**
 * Same-origin download URL. The browser follows it with the session cookie and
 * receives the filename through Content-Disposition.
 */
export function artifactUrl(taskId: string, key: string, basePath = '/chat'): string {
  return withApiBase(`${basePath}/tasks/${encodeURIComponent(taskId)}/files/${encodeURIComponent(key)}`)
}
