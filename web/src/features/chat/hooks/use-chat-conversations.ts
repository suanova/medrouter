import { useCallback, useEffect, useMemo, useState } from 'react'

import { loadConversations, newChatId, saveConversations, trimConversations } from '../lib/conversations'
import type { ChatConversation } from '../types'

/**
 * Conversation history lives in localStorage, keyed by user id, so one browser
 * can hold separate histories for separate accounts and the server keeps no
 * chat transcript.
 */
export function useChatConversations(
  userId: number | null,
  defaultPreset: string,
  defaultModel: string,
  scope = 'chat'
) {
  // Keep the owner, storage scope and list together. A render that happens
  // before the load effect finishes still carries the previous owner/scope, so
  // it cannot persist an empty or stale list under the new key.
  const [history, setHistory] = useState<{
    userId: number | null
    scope: string
    conversations: ChatConversation[]
  }>({ userId: null, scope, conversations: [] })
  const [activeId, setActiveId] = useState<string | null>(null)
  const conversations = history.conversations

  useEffect(() => {
    if (userId === null || userId <= 0) {
      setHistory({ userId: null, scope, conversations: [] })
      setActiveId(null)
      return
    }
    const loaded = loadConversations(userId, scope).map((conversation) =>
      conversation.sessionId
        ? conversation
        : {
            ...conversation,
            sessionId:
              conversation.turns.find((turn) => turn.sessionId)?.sessionId ||
              newChatId('api'),
            sessionFresh: !conversation.turns.some((turn) => turn.sessionId || turn.taskId),
          }
    )
    setHistory({ userId, scope, conversations: loaded })
    setActiveId(loaded[0]?.id ?? null)
  }, [userId, scope])

  useEffect(() => {
    if (
      userId === null ||
      userId <= 0 ||
      history.userId !== userId ||
      history.scope !== scope
    ) {
      return
    }
    saveConversations(history.userId, trimConversations(history.conversations), history.scope)
  }, [history, scope, userId])

  const updateConversations = useCallback(
    (updater: (current: ChatConversation[]) => ChatConversation[]) => {
      setHistory((current) => ({ ...current, conversations: updater(current.conversations) }))
    },
    []
  )

  const activeConversation = useMemo(
    () => conversations.find((conversation) => conversation.id === activeId) ?? null,
    [conversations, activeId]
  )

  const createConversation = useCallback(
    (options?: { preset?: string; model?: string }): ChatConversation => {
      const now = Date.now()
      const conversation: ChatConversation = {
        id: newChatId('conv'),
        title: '',
        preset: options?.preset ?? defaultPreset,
        model: options?.model ?? defaultModel,
        // Uploads and workspace directories are scoped by sessionId, and
        // uploads can happen before the first submit creates the task.
        sessionId: newChatId('api'),
        sessionFresh: true,
        turns: [],
        createdAt: now,
        updatedAt: now,
      }
      updateConversations((current) => [conversation, ...current])
      setActiveId(conversation.id)
      return conversation
    },
    [defaultPreset, defaultModel, updateConversations]
  )

  const updateConversation = useCallback(
    (conversationId: string, update: (conversation: ChatConversation) => ChatConversation) => {
      updateConversations((current) =>
        current.map((conversation) =>
          conversation.id === conversationId ? update(conversation) : conversation
        )
      )
    },
    [updateConversations]
  )

  const removeConversation = useCallback(
    (conversationId: string) => {
      updateConversations((current) => {
        const next = current.filter((conversation) => conversation.id !== conversationId)
        setActiveId((selected) =>
          selected === conversationId ? (next[0]?.id ?? null) : selected
        )
        return next
      })
    },
    [updateConversations]
  )

  return {
    conversations,
    activeConversation,
    activeId,
    selectConversation: setActiveId,
    createConversation,
    updateConversation,
    removeConversation,
  }
}
