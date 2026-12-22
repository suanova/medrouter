import { queryOptions } from '@tanstack/react-query'

import { CATALOG_RETRY_COUNT, catalogRetryDelay } from '@/lib/catalog-query'

import {
  DatasetNotFoundError,
  fetchDatasetDetail,
  fetchDatasetList,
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
