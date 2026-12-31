import { useCallback, useEffect, useState } from 'react'

import { apiErrorMessage } from '@/lib/api'

import { cancelTurn, fetchTurn, submitTurn } from '../api'
import {
  applyTaskToTurn,
  newChatId,
  titleFromPrompt,
  updateTurn,
} from '../lib/conversations'
import type { ChatAttachment, ChatConversation, ChatTurn } from '../types'

const POLL_INTERVAL_MS = 2000
// A transient network failure should not kill a turn the runtime is still
// working on; give up only after this many consecutive failed polls.
const MAX_POLL_FAILURES = 5

type UpdateConversation = (
  conversationId: string,
  update: (conversation: ChatConversation) => ChatConversation
) => void

// A runtime restart loses the in-memory session handle; the retry below is
// stateless, so carry a compact transcript to keep the conversation useful.
const RECAP_MAX_CHARS = 8000
const RECAP_TURN_MAX_CHARS = 2000

function recapPrompt(conversation: ChatConversation, prompt: string): string {
  const earlier = conversation.turns.filter((turn) => turn.state !== 'failed' && turn.reply)
  if (earlier.length === 0) return prompt
  const lines = ['[Previous conversation]']
  for (const turn of earlier.slice(-10)) {
    lines.push('User: ' + turn.prompt)
    lines.push('Assistant: ' + turn.reply.slice(0, RECAP_TURN_MAX_CHARS))
  }
  lines.push('[End previous conversation]', '', prompt)
  const text = lines.join('\n')
  return text.length > RECAP_MAX_CHARS ? text.slice(text.length - RECAP_MAX_CHARS) : text
}

/** Submit, cancel and status polling for the active conversation. */
export function useChatTask(updateConversation: UpdateConversation, apiBase = '/chat') {
  const [sending, setSending] = useState(false)
  const [canceling, setCanceling] = useState(false)

  const sendPrompt = useCallback(
    async (
      conversation: ChatConversation,
      prompt: string,
      attachments: ChatAttachment[]
    ): Promise<string | null> => {
      const turn: ChatTurn = {
        id: newChatId('turn'),
        prompt,
        attachments,
        taskId: '',
        sessionId: conversation.sessionId,
        state: 'running',
        reply: '',
        toolCalls: [],
        artifacts: [],
        startedAt: Date.now(),
      }
      updateConversation(conversation.id, (current) => ({
        ...current,
        title: current.title || titleFromPrompt(prompt),
        turns: [...current.turns, turn],
        updatedAt: Date.now(),
      }))
      setSending(true)
      try {
        const hasPriorTasks = conversation.turns.some((item) => item.taskId && item.reply)
        const preallocated = conversation.sessionFresh === true
        const task = await submitTurn({
          prompt:
            preallocated && hasPriorTasks ? recapPrompt(conversation, prompt) : prompt,
          sessionId: conversation.sessionId || undefined,
          // Only a preallocated/replacement id may silently create a session.
          // Established sessions return 404 so the recap retry below runs.
          newSession: Boolean(conversation.sessionId) && preallocated,
          preset: conversation.preset || undefined,
          model: conversation.model || undefined,
          attachments: attachments.length > 0 ? attachments : undefined,
        }, apiBase)
        updateConversation(conversation.id, (current) => ({
          ...current,
          sessionId: task.sessionId || current.sessionId,
          sessionFresh: false,
          turns: current.turns.map((item) =>
            item.id === turn.id
              ? {
                  ...item,
                  taskId: task.taskId,
                  sessionId: task.sessionId || item.sessionId,
                  rawStatus: task.status,
                }
              : item
          ),
          updatedAt: Date.now(),
        }))
        return null
      } catch (error) {
        const message = apiErrorMessage(error) ?? 'Could not start the turn'
        const expired = apiErrorCode(error) === 'SESSION_EXPIRED'
        if (expired) {
          // The runtime no longer holds this session (restart or scale-in).
          // Start a fresh session transparently and carry a compact transcript
          // so the user does not have to resend the conversation. Uploaded
          // attachments live under the old session directory, so keep that ID
          // when attachments are present to preserve attachment ownership.
          const retrySessionId =
            conversation.sessionId && attachments.length === 0
              ? newChatId('api')
              : conversation.sessionId
          try {
            const task = await submitTurn({
              prompt: recapPrompt(conversation, prompt),
              sessionId: retrySessionId || undefined,
              newSession: Boolean(retrySessionId),
              preset: conversation.preset || undefined,
              model: conversation.model || undefined,
              attachments: attachments.length > 0 ? attachments : undefined,
            }, apiBase)
            updateConversation(conversation.id, (current) => ({
              ...current,
              sessionId: task.sessionId || retrySessionId || '',
              sessionFresh: false,
              turns: current.turns.map((item) =>
                item.id === turn.id
                  ? {
                      ...item,
                      taskId: task.taskId,
                      sessionId: task.sessionId || item.sessionId,
                      rawStatus: task.status,
                    }
                  : item
              ),
              updatedAt: Date.now(),
            }))
            return null
          } catch (retryError) {
            const retryMessage = apiErrorMessage(retryError) ?? message
            updateConversation(conversation.id, (current) => ({
              ...updateTurn(current, turn.id, (item) => ({
                ...item,
                state: 'failed',
                error: retryMessage,
                errorCode: apiErrorCode(retryError) ?? undefined,
                finishedAt: Date.now(),
              })),
              sessionId: '',
              sessionFresh: false,
            }))
            return retryMessage
          }
        }
        updateConversation(conversation.id, (current) => ({
          ...updateTurn(current, turn.id, (item) => ({
            ...item,
            state: 'failed',
            error: message,
            errorCode: apiErrorCode(error) ?? undefined,
            finishedAt: Date.now(),
          })),
          sessionId: current.sessionId,
        }))
        return message
      } finally {
        setSending(false)
      }
    },
    [apiBase, updateConversation]
  )

  const cancel = useCallback(
    async (conversation: ChatConversation): Promise<string | null> => {
      const running = [...conversation.turns]
        .reverse()
        .find((turn) => turn.state === 'running' && turn.taskId)
      if (!running) {
        return null
      }
      setCanceling(true)
      try {
        await cancelTurn(running.taskId, apiBase)
        // The task settles as canceled on a later poll; showing the request
        // immediately keeps the button from being pressed twice.
        updateConversation(conversation.id, (current) =>
          updateTurn(current, running.id, (turn) => ({ ...turn, rawStatus: 'cancel-requested' }))
        )
        return null
      } catch (error) {
        return apiErrorMessage(error) ?? 'Could not stop the turn'
      } finally {
        setCanceling(false)
      }
    },
    [apiBase, updateConversation]
  )

  return { sendPrompt, cancel, sending, canceling }
}

/**
 * Poll every running turn until it settles. The effect is keyed by the set of
 * running turns, so once one finishes the timer restarts without it.
 */
export function useChatPolling(
  conversation: ChatConversation | null,
  updateConversation: UpdateConversation,
  apiBase = '/chat'
): void {
  const runningKey =
    conversation?.turns
      .filter((turn) => turn.state === 'running' && turn.taskId)
      .map((turn) => `${turn.id}:${turn.taskId}`)
      .join('|') ?? ''

  useEffect(() => {
    if (!conversation || !runningKey) {
      return
    }
    const conversationId = conversation.id
    const running = conversation.turns.filter((turn) => turn.state === 'running' && turn.taskId)
    let stopped = false
    let timer: number | undefined
    const failures = new Map<string, number>()

    const tick = async () => {
      for (const turn of running) {
        try {
          const task = await fetchTurn(turn.taskId, apiBase)
          if (stopped) {
            return
          }
          failures.delete(turn.id)
          updateConversation(conversationId, (current) =>
            updateTurn(current, turn.id, (item) => applyTaskToTurn(item, task))
          )
        } catch (error) {
          if (stopped) {
            return
          }
          const count = (failures.get(turn.id) ?? 0) + 1
          failures.set(turn.id, count)
          const notFound = isNotFound(error)
          if (!notFound && count < MAX_POLL_FAILURES) {
            continue
          }
          const message = apiErrorMessage(error) ?? 'Lost contact with the agent'
          updateConversation(conversationId, (current) => ({
            ...updateTurn(current, turn.id, (item) => ({
              ...item,
              state: 'failed',
              error: message,
              errorCode: apiErrorCode(error) ?? (notFound ? 'TASK_NOT_FOUND' : undefined),
              finishedAt: Date.now(),
            })),
            // The task lived on a pod that no longer knows it; continuation
            // would fail the same way, so the next message starts fresh.
            sessionId: notFound ? '' : current.sessionId,
            sessionFresh: false,
          }))
        }
      }
      if (!stopped) {
        timer = window.setTimeout(tick, POLL_INTERVAL_MS)
      }
    }

    void tick()
    return () => {
      stopped = true
      if (timer !== undefined) {
        window.clearTimeout(timer)
      }
    }
    // Keyed by the running set, not the whole conversation: a poll that only
    // adds reply text must not restart the timer.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [apiBase, conversation?.id, runningKey, updateConversation])
}

function apiErrorCode(error: unknown): string | null {
  if (typeof error === 'object' && error !== null && 'response' in error) {
    const payload = (error as { response?: { data?: { code?: unknown } } }).response?.data
    if (payload && typeof payload.code === 'string') {
      return payload.code
    }
  }
  return null
}

function isNotFound(error: unknown): boolean {
  return (
    typeof error === 'object' &&
    error !== null &&
    'response' in error &&
    (error as { response?: { status?: number } }).response?.status === 404
  )
}
