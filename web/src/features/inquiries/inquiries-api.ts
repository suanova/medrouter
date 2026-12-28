import { api, type ApiEnvelope } from '@/lib/api'

export interface LicenseInquiryItem {
  id: number
  resource_type: 'model' | 'dataset'
  name: string
  publisher: string
  user_id: number
  username: string
  organization: string
  contact: string
  purpose: string
  status: string
  created_at: string
}

export interface LicenseInquiryPage {
  total: number
  inquiries: LicenseInquiryItem[]
  limit: number
  offset: number
  has_more: boolean
}

function unwrap<T>(envelope: ApiEnvelope<T>): T {
  if (!envelope.success || envelope.data === undefined) {
    throw new Error(envelope.message || 'Request failed')
  }
  return envelope.data
}

export async function fetchLicenseInquiries(
  page: number,
  pageSize = 50
): Promise<LicenseInquiryPage> {
  const response = await api.get<ApiEnvelope<LicenseInquiryPage>>(
    '/admin/license-inquiries',
    { params: { limit: pageSize, offset: Math.max(0, page - 1) * pageSize } }
  )
  return unwrap(response.data)
}