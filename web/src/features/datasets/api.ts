import axios from 'axios'

import type { FilePreview, FilePreviewParams } from '@/features/files/types'
import { api, type ApiEnvelope } from '@/lib/api'

import type {
  DatasetDetail,
  DatasetDownload,
  DatasetFiles,
  DatasetList,
} from './types'

export class DatasetNotFoundError extends Error {
  constructor() {
    super('Dataset not found')
    this.name = 'DatasetNotFoundError'
  }
}

function unwrap<T>(envelope: ApiEnvelope<T>): T {
  if (!envelope.success || envelope.data === undefined) {
    throw new Error(envelope.message || 'The request could not be completed.')
  }
  return envelope.data
}

export async function fetchDatasetList(mine = false): Promise<DatasetList> {
  const response = await api.get<ApiEnvelope<DatasetList>>(
    '/datasets',
    mine ? { params: { mine: 1 } } : undefined
  )
  return unwrap(response.data)
}

export interface DatasetPageParams {
  limit: number
  cursor?: string
  q?: string
  task?: string
  sort?: string
  mine?: boolean
}

export async function fetchDatasetPage(params: DatasetPageParams): Promise<DatasetList> {
  const query = new URLSearchParams()
  query.set('limit', String(params.limit))
  if (params.cursor) query.set('cursor', params.cursor)
  const q = params.q?.trim()
  if (q) query.set('q', q)
  const task = params.task?.trim()
  if (task) query.set('task', task)
  if (params.sort) query.set('sort', params.sort)
  if (params.mine) query.set('mine', '1')
  const response = await api.get<ApiEnvelope<DatasetList>>(`/datasets?${query.toString()}`)
  const data = unwrap(response.data)
  if (params.cursor && !data.available) {
    throw new Error(data.message || data.reason || 'The catalog is temporarily unavailable.')
  }
  return data
}

export async function fetchDatasetDetail(name: string): Promise<DatasetDetail> {
  try {
    const response = await api.get<ApiEnvelope<DatasetDetail>>(
      `/datasets/${encodeURIComponent(name)}`
    )
    return unwrap(response.data)
  } catch (error) {
    if (axios.isAxiosError(error) && error.response?.status === 404) {
      throw new DatasetNotFoundError()
    }
    throw error
  }
}

export interface DatasetFilesParams {
  ref?: string
  prefix?: string
  cursor?: string
  limit?: number
}

export async function fetchDatasetFiles(
  name: string,
  params: DatasetFilesParams
): Promise<DatasetFiles> {
  const response = await api.get<ApiEnvelope<DatasetFiles>>(
    `/datasets/${encodeURIComponent(name)}/files`,
    { params }
  )
  return unwrap(response.data)
}

export async function fetchDatasetDownloadUrl(
  name: string,
  params: { ref?: string; path: string }
): Promise<DatasetDownload> {
  const response = await api.get<ApiEnvelope<DatasetDownload>>(
    `/datasets/${encodeURIComponent(name)}/files/download`,
    { params }
  )
  return unwrap(response.data)
}

export async function fetchDatasetPreview(
  name: string,
  params: FilePreviewParams
): Promise<FilePreview> {
  const response = await api.get<ApiEnvelope<FilePreview>>(
    `/datasets/${encodeURIComponent(name)}/files/preview`,
    { params }
  )
  return unwrap(response.data)
}
