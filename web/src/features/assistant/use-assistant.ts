import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { askAssistant, type AssistantHistoryTurn } from './api'
import type { AssistantMessage, AssistantSuggestion } from './types'

function newId(): string {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID()
  }
  return `${Date.now()}-${Math.random().toString(36).slice(2)}`
}

const MAX_HISTORY_TURNS = 6

/**
 * Conversation state for the help widget.
 *
 * The server answers built-in questions from its own knowledge base, so Ask
 * distinguishes "clicked a suggestion" (topicId) from "typed a question"
 * (message). Both paths render the same way.
 */
export function useAssistant() {
  const { i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const [messages, setMessages] = useState<AssistantMessage[]>([])
  const [pending, setPending] = useState(false)

  const history = useMemo<AssistantHistoryTurn[]>(
    () =>
      messages
        .filter((message) => message.role === 'user' || (message.role === 'assistant' && !message.pending))
        .slice(-MAX_HISTORY_TURNS)
        .map((message) => ({ role: message.role as 'user' | 'assistant', content: message.content })),
    [messages]
  )

  const ask = useCallback(
    async (input: { topicId?: string; question: string }) => {
      if (pending) return
      const question = input.question.trim()
      if (!question) return

      const pendingId = newId()
      setMessages((current) => [
        ...current,
        { id: newId(), role: 'user', content: question },
        { id: pendingId, role: 'assistant', content: '', pending: true },
      ])
      setPending(true)

      try {
        const reply = await askAssistant({
          topicId: input.topicId,
          message: input.topicId ? undefined : question,
          history,
          locale,
        })
        setMessages((current) =>
          current.map((message) =>
            message.id === pendingId
              ? {
                  id: pendingId,
                  role: 'assistant',
                  content: reply.answer,
                  links: reply.links ?? [],
                  suggestions: reply.suggestions ?? [],
                  refusal: reply.source === 'refusal',
                }
              : message
          )
        )
      } catch (error) {
        const detail = error instanceof Error ? error.message : ''
        setMessages((current) =>
          current.map((message) =>
            message.id === pendingId
              ? { id: pendingId, role: 'notice', content: detail }
              : message
          )
        )
      } finally {
        setPending(false)
      }
    },
    [history, locale, pending]
  )

  const retry = useCallback(
    (suggestion: AssistantSuggestion) => {
      const question = locale === 'zh' ? suggestion.question_zh : suggestion.question_en
      void ask({ topicId: suggestion.topic_id, question })
    },
    [ask, locale]
  )

  const reset = useCallback(() => setMessages([]), [])

  return { messages, pending, ask, retry, reset, locale }
}