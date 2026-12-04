import { createFileRoute } from '@tanstack/react-router'

import '@/features/models/models.css'
import '@/features/chat/chat.css'
import { ChatPage } from '@/features/chat/chat-page'

export const Route = createFileRoute('/_authenticated/chat')({
  validateSearch: (search: Record<string, unknown>) => {
    const params: { model?: string; new?: string } = {}
    if (typeof search.model === 'string' && search.model) {
      params.model = search.model
    }
    if (typeof search.new === 'string' && search.new) {
      params.new = search.new
    }
    return params
  },
  component: ChatPage,
})
