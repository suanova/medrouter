import { infiniteQueryOptions, queryOptions } from '@tanstack/react-query'

import { CATALOG_RETRY_COUNT, catalogRetryDelay } from '@/lib/catalog-query'

import {
  DatasetNotFoundError,
  fetchDatasetDetail,
  fetchDatasetList,
  fetchDatasetPage,
} from './api'

export const datasetListQueryOptions = queryOptions({
  queryKey: ['datasets', 'list'],
  queryFn: () => fetchDatasetList(false),
  staleTime: 30_000,
  retry: CATALOG_RETRY_COUNT,
  retryDelay: catalogRetryDelay,
})

export const myDatasetListQueryOptions = queryOptions({
  queryKey: ['datasets', 'list', 'mine'],
  queryFn: () => fetchDatasetList(true),
  staleTime: 30_000,
  retry: CATALOG_RETRY_COUNT,
  retryDelay: catalogRetryDelay,
})

export function datasetDetailQueryOptions(name: string) {
  return queryOptions({
    queryKey: ['datasets', 'detail', name],
    queryFn: () => fetchDatasetDetail(name),
    staleTime: 30_000,
    retry: (failureCount, error) =>
      !(error instanceof DatasetNotFoundError) && failureCount < CATALOG_RETRY_COUNT,
    retryDelay: catalogRetryDelay,
  })
}

export const DATASET_PAGE_SIZE = 20

export interface DatasetPageQuery {
  q?: string
  task?: string
  sort?: string
  mine?: boolean
}

export function datasetPageQueryOptions(params: DatasetPageQuery) {
  const normalized = {
    q: params.q?.trim() || undefined,
    task: params.task?.trim() || undefined,
    sort: params.sort,
    mine: Boolean(params.mine),
  }
  return infiniteQueryOptions({
    queryKey: ['datasets', 'page', normalized] as const,
    queryFn: ({ pageParam }) =>
      fetchDatasetPage({ ...normalized, limit: DATASET_PAGE_SIZE, cursor: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (lastPage) =>
      lastPage.has_more && lastPage.next_cursor ? lastPage.next_cursor : undefined,
    staleTime: 30_000,
    retry: CATALOG_RETRY_COUNT,
    retryDelay: catalogRetryDelay,
  })
}
