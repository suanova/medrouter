import { infiniteQueryOptions, queryOptions } from '@tanstack/react-query'

import { CATALOG_RETRY_COUNT, catalogRetryDelay } from '@/lib/catalog-query'

import type { DiscussionKind } from './types'

import {
  fetchDiscussionReplies,
  fetchDiscussions,
  fetchModelDetail,
  fetchModelList,
  fetchModelPage,
  ModelNotFoundError,
} from './api'

export const modelListQueryOptions = queryOptions({
  queryKey: ['models', 'list'],
  queryFn: () => fetchModelList(false),
  staleTime: 30_000,
  retry: CATALOG_RETRY_COUNT,
  retryDelay: catalogRetryDelay,
})

export const myModelListQueryOptions = queryOptions({
  queryKey: ['models', 'list', 'mine'],
  queryFn: () => fetchModelList(true),
  staleTime: 30_000,
  retry: CATALOG_RETRY_COUNT,
  retryDelay: catalogRetryDelay,
})

export function modelDetailQueryOptions(name: string) {
  return queryOptions({
    queryKey: ['models', 'detail', name],
    queryFn: () => fetchModelDetail(name),
    staleTime: 30_000,
    retry: (failureCount, error) =>
      !(error instanceof ModelNotFoundError) && failureCount < CATALOG_RETRY_COUNT,
    retryDelay: catalogRetryDelay,
  })
}

export const DISCUSSION_THREAD_PAGE_SIZE = 20
export const DISCUSSION_REPLY_PAGE_SIZE = 50

// Discussion responses include viewer-dependent can_delete flags, so every
// query key includes the viewer scope to avoid reusing another session's rows.
export function discussionsQueryOptions(
  kind: DiscussionKind,
  name: string,
  viewerKey: string
) {
  return infiniteQueryOptions({
    queryKey: ['discussions', kind, name, viewerKey] as const,
    queryFn: ({ pageParam }) =>
      fetchDiscussions(kind, name, {
        limit: DISCUSSION_THREAD_PAGE_SIZE,
        offset: pageParam,
      }),
    initialPageParam: 0,
    getNextPageParam: (lastPage) =>
      lastPage.has_more ? lastPage.offset + lastPage.threads.length : undefined,
    staleTime: 10_000,
  })
}

export function discussionRepliesQueryOptions(
  kind: DiscussionKind,
  name: string,
  threadId: number,
  viewerKey: string
) {
  return infiniteQueryOptions({
    queryKey: ['discussions', kind, name, viewerKey, threadId, 'replies'] as const,
    queryFn: ({ pageParam }) =>
      fetchDiscussionReplies(kind, name, threadId, {
        limit: DISCUSSION_REPLY_PAGE_SIZE,
        offset: pageParam,
      }),
    initialPageParam: 0,
    getNextPageParam: (lastPage) =>
      lastPage.has_more ? lastPage.offset + lastPage.replies.length : undefined,
    staleTime: 10_000,
  })
}

export const MODEL_PAGE_SIZE = 24

export interface ModelPageQuery {
  q?: string
  department?: string[]
  modality?: string[]
  task?: string[]
  evidence?: string[]
  license?: string[]
  sort?: string
  mine?: boolean
}

// modelPageQueryOptions backs the library's lazy loading: each page is
// filtered, sorted and counted on the server, and the next page continues from
// the opaque cursor returned by the previous response.
export function modelPageQueryOptions(params: ModelPageQuery) {
  const normalized = {
    q: params.q?.trim() || undefined,
    department: (params.department ?? []).map((value) => value.trim()).filter(Boolean),
    modality: (params.modality ?? []).map((value) => value.trim()).filter(Boolean),
    task: (params.task ?? []).map((value) => value.trim()).filter(Boolean),
    evidence: (params.evidence ?? []).map((value) => value.trim()).filter(Boolean),
    license: (params.license ?? []).map((value) => value.trim()).filter(Boolean),
    sort: params.sort,
    mine: Boolean(params.mine),
  }
  return infiniteQueryOptions({
    queryKey: ['models', 'page', normalized] as const,
    queryFn: ({ pageParam }) =>
      fetchModelPage({ ...normalized, limit: MODEL_PAGE_SIZE, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (lastPage) =>
      lastPage.has_more && lastPage.next_cursor ? lastPage.next_cursor : undefined,
    staleTime: 30_000,
    retry: CATALOG_RETRY_COUNT,
    retryDelay: catalogRetryDelay,
  })
}
