import { createFileRoute } from '@tanstack/react-router'

import { ModelDetailPage } from '@/features/models/components/model-detail-page'
import { modelDetailSearchSchema } from '@/features/models/search'

export const Route = createFileRoute('/models/$name')({
  validateSearch: modelDetailSearchSchema,
  component: ModelDetailPage,
})
