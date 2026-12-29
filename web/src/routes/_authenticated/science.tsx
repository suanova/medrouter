import { createFileRoute } from '@tanstack/react-router'

import '@/features/chat/chat.css'
import { SciencePage } from '@/features/science/science-page'

export const Route = createFileRoute('/_authenticated/science')({
  component: SciencePage,
})