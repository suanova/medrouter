import { api, type ApiEnvelope } from '@/lib/api'

export type AuditKind = 'page_view' | 'click' | 'download' | 'api'

export interface AuditLogItem {
  id: number
  kind: AuditKind
  user_id?: number | null
  username: string
  method: string
  path: string
  target: string
  status: number
  duration_ms: number
  ip: string
  user_agent: string
  referrer: string
  created_at: string
}

export interface AuditLogPage {
  items: AuditLogItem[]
  total: number
  page: number
  page_size: number
}

export interface AuditLogFilters {
  user_id?: string
  kind?: string
  q?: string
  from?: string
  to?: string
  page?: number
  page_size?: number
}

function unwrap<T>(envelope: ApiEnvelope<T>): T {
  if (!envelope.success || envelope.data === undefined) {
    throw new Error(envelope.message || 'Request failed')
  }
  return envelope.data
}

export async function fetchAuditLogs(filters: AuditLogFilters): Promise<AuditLogPage> {
  const params: Record<string, string | number> = {}
  if (filters.user_id) params.user_id = filters.user_id
  if (filters.kind) params.kind = filters.kind
  if (filters.q) params.q = filters.q
  if (filters.from) params.from = filters.from
  if (filters.to) params.to = filters.to
  if (filters.page) params.page = filters.page
  if (filters.page_size) params.page_size = filters.page_size
  const response = await api.get<ApiEnvelope<AuditLogPage>>('/admin/audit-logs', { params })
  return unwrap(response.data)
}
