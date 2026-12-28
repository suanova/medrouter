import { createFileRoute } from '@tanstack/react-router'

import { LicenseInquiriesPage } from '@/features/inquiries/inquiries-page'

export const Route = createFileRoute('/_authenticated/inquiries')({
  component: LicenseInquiriesPage,
})