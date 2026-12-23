import { queryOptions } from '@tanstack/react-query'

import { CATALOG_RETRY_COUNT, catalogRetryDelay } from '@/lib/catalog-query'

import type { DiscussionKind } from './types'

import {
  fetchDiscussionReplies,
  fetchDiscussions,
  fetchModelDetail,
  fetchModelList,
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

export function discussionsQueryOptions(kind: DiscussionKind, name: string) {
  return queryOptions({
    queryKey: ['discussions', kind, name] as const,
    queryFn: () => fetchDiscussions(kind, name),
    staleTime: 10_000,
  })
}

export function discussionRepliesQueryOptions(
  kind: DiscussionKind,
  name: string,
  threadId: number
) {
  return queryOptions({
    queryKey: ['discussions', kind, name, threadId, 'replies'] as const,
    queryFn: () => fetchDiscussionReplies(kind, name, threadId),
    staleTime: 10_000,
  })
}
