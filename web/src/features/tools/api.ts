import { api, type ApiEnvelope } from '@/lib/api'

export type InvokeKind = 'ner' | 'zeroshot' | 'rerank' | 'segment' | 'totalseg'

export interface InvokePayload {
  action: InvokeKind
  text?: string
  image_b64?: string
  nifti_b64?: string
  labels?: string[]
  query?: string
  articles?: string[]
  box?: number[]
  points?: number[][]
  point_labels?: number[]
  task?: string
}

export interface NerEntity {
  entity_group: string
  word: string
  score: number
  start: number
  end: number
}

export interface NerResult {
  entities: NerEntity[]
}

export interface ScoreResult {
  /** One score per input label (zero-shot) or candidate article (rerank). */
  scores: number[]
}

export interface SegmentResult {
  mask_b64: string
  score: number
}

export interface TotalSegResult {
  zip_b64: string
}

export async function invokeModel(
  name: string,
  payload: InvokePayload
): Promise<Record<string, unknown>> {
  const response = await api.post<ApiEnvelope<{ result: Record<string, unknown> }>>(
    `/studio/models/${encodeURIComponent(name)}/invoke`,
    payload,
    // Segmentation and TotalSegmentator can run for minutes.
    { timeout: 35 * 60 * 1000 }
  )
  return response.data.data?.result ?? {}
}
