import { createFileRoute } from '@tanstack/react-router'

import { DatasetDetailPage } from '@/features/datasets/components/dataset-detail-page'
import { datasetDetailSearchSchema } from '@/features/datasets/search'

export const Route = createFileRoute('/datasets/$name')({
  validateSearch: datasetDetailSearchSchema,
  component: DatasetDetailPage,
})
