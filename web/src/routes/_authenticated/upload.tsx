import { createFileRoute } from '@tanstack/react-router'

import { UploadPage } from '@/features/uploads/upload-page'
import { uploadSearchSchema } from '@/features/uploads/search'

export const Route = createFileRoute('/_authenticated/upload')({
  validateSearch: uploadSearchSchema,
  component: UploadPage,
})
