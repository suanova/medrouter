import { createFileRoute } from '@tanstack/react-router'

import '@/features/models/models.css'
import '@/features/chat/chat.css'
import { ChatPage } from '@/features/chat/chat-page'
import { chatSearchSchema } from '@/features/chat/search'

export const Route = createFileRoute('/_authenticated/chat')({
  validateSearch: chatSearchSchema,
  component: ChatPage,
})
