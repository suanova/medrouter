import axios from 'axios'

import type {
  FileDownload,
  FileDownloadParams,
  FileListing,
  FilePreview,
  FilePreviewParams,
  FilesPageParams,
} from '@/features/files/types'
import { api, type ApiEnvelope } from '@/lib/api'

import type {
  DiscussionKind,
  DiscussionReply,
  DiscussionReplyList,
  DiscussionThread,
  DiscussionThreadList,
  LicenseInquiry,
  LicenseInquiryInput,
  ModelDetail,
  ModelList,
} from './types'

export class ModelNotFoundError extends Error {
  constructor() {
    super('Model not found')
    this.name = 'ModelNotFoundError'
  }
}

// ApiBusinessError preserves the server's business code on HTTP-200 failures
// so callers can render a localized explanation instead of a generic fallback.
export class ApiBusinessError extends Error {
  code?: string

  constructor(message: string, code?: string) {
    super(message)
    this.name = 'ApiBusinessError'
    this.code = code
  }
}

function unwrap<T>(envelope: ApiEnvelope<T>): T {
  if (!envelope.success || envelope.data === undefined) {
    throw new ApiBusinessError(
      envelope.message || 'The request could not be completed.',
      envelope.code
    )
  }
  return envelope.data
}

export async function fetchModelList(mine = false): Promise<ModelList> {
  const response = await api.get<ApiEnvelope<ModelList>>(
    '/models',
    mine ? { params: { mine: 1 } } : undefined
  )
  return unwrap(response.data)
}

export interface ModelPageParams {
  limit: number
  cursor?: string
  q?: string
  sort?: string
  mine?: boolean
  department?: string[]
  modality?: string[]
  task?: string[]
  evidence?: string[]
  license?: string[]
}

const MODEL_FACET_PARAMS = ['department', 'modality', 'task', 'evidence', 'license'] as const

// fetchModelPage requests one server-filtered, server-sorted page of the model
// catalog. Repeating facet keys (department=a&department=b) keeps the query
// string small and maps directly to Go's QueryArray.
export async function fetchModelPage(params: ModelPageParams): Promise<ModelList> {
  const query = new URLSearchParams()
  query.set('limit', String(params.limit))
  if (params.cursor) query.set('cursor', params.cursor)
  const q = params.q?.trim()
  if (q) query.set('q', q)
  if (params.sort) query.set('sort', params.sort)
  if (params.mine) query.set('mine', '1')
  for (const key of MODEL_FACET_PARAMS) {
    for (const value of params[key] ?? []) {
      const trimmed = value.trim()
      if (trimmed) query.append(key, trimmed)
    }
  }
  const response = await api.get<ApiEnvelope<ModelList>>(`/models?${query.toString()}`)
  const data = unwrap(response.data)
  if (params.cursor && !data.available) {
    throw new Error(data.message || data.reason || 'The catalog is temporarily unavailable.')
  }
  return data
}

export async function fetchModelDetail(name: string): Promise<ModelDetail> {
  try {
    const response = await api.get<ApiEnvelope<ModelDetail>>(
      `/models/${encodeURIComponent(name)}`
    )
    return unwrap(response.data)
  } catch (error) {
    if (axios.isAxiosError(error) && error.response?.status === 404) {
      throw new ModelNotFoundError()
    }
    throw error
  }
}

export async function fetchModelFiles(
  name: string,
  params: FilesPageParams
): Promise<FileListing> {
  const response = await api.get<ApiEnvelope<FileListing>>(
    `/models/${encodeURIComponent(name)}/files`,
    { params }
  )
  return unwrap(response.data)
}

export async function fetchModelDownloadUrl(
  name: string,
  params: FileDownloadParams
): Promise<FileDownload> {
  const response = await api.get<ApiEnvelope<FileDownload>>(
    `/models/${encodeURIComponent(name)}/files/download`,
    { params }
  )
  return unwrap(response.data)
}

export async function fetchModelPreview(
  name: string,
  params: FilePreviewParams
): Promise<FilePreview> {
  const response = await api.get<ApiEnvelope<FilePreview>>(
    `/models/${encodeURIComponent(name)}/files/preview`,
    { params }
  )
  return unwrap(response.data)
}

function discussionBase(kind: DiscussionKind, name: string): string {
  const segment = kind === 'model' ? 'models' : 'datasets'
  return `/${segment}/${encodeURIComponent(name)}/discussions`
}

export interface DiscussionPageParams {
  limit?: number
  offset?: number
}

export async function fetchDiscussions(
  kind: DiscussionKind,
  name: string,
  params: DiscussionPageParams = {}
): Promise<DiscussionThreadList> {
  const response = await api.get<ApiEnvelope<DiscussionThreadList>>(
    discussionBase(kind, name),
    { params }
  )
  return unwrap(response.data)
}

export async function createDiscussion(
  kind: DiscussionKind,
  name: string,
  input: { title: string; body: string }
): Promise<DiscussionThread> {
  const response = await api.post<ApiEnvelope<DiscussionThread>>(
    discussionBase(kind, name),
    input
  )
  return unwrap(response.data)
}

export async function fetchDiscussionReplies(
  kind: DiscussionKind,
  name: string,
  threadId: number,
  params: DiscussionPageParams = {}
): Promise<DiscussionReplyList> {
  const response = await api.get<ApiEnvelope<DiscussionReplyList>>(
    `${discussionBase(kind, name)}/${threadId}/replies`,
    { params }
  )
  return unwrap(response.data)
}

export async function createDiscussionReply(
  kind: DiscussionKind,
  name: string,
  threadId: number,
  body: string
): Promise<DiscussionReply> {
  const response = await api.post<ApiEnvelope<DiscussionReply>>(
    `${discussionBase(kind, name)}/${threadId}/replies`,
    { body }
  )
  return unwrap(response.data)
}

export async function deleteDiscussion(
  kind: DiscussionKind,
  name: string,
  threadId: number
): Promise<void> {
  const response = await api.delete<ApiEnvelope<{ id: number }>>(
    `${discussionBase(kind, name)}/${threadId}`
  )
  unwrap(response.data)
}

export async function createLicenseInquiry(
  kind: DiscussionKind,
  name: string,
  input: LicenseInquiryInput
): Promise<LicenseInquiry> {
  const segment = kind === 'model' ? 'models' : 'datasets'
  const response = await api.post<ApiEnvelope<LicenseInquiry>>(
    `/${segment}/${encodeURIComponent(name)}/license-inquiries`,
    input
  )
  return unwrap(response.data)
}

export async function deleteDiscussionReply(
  kind: DiscussionKind,
  name: string,
  threadId: number,
  replyId: number
): Promise<void> {
  const response = await api.delete<ApiEnvelope<{ id: number }>>(
    `${discussionBase(kind, name)}/${threadId}/replies/${replyId}`
  )
  unwrap(response.data)
}
