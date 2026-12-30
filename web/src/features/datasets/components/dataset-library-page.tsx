import { getRouteApi } from '@tanstack/react-router'
import { useInfiniteQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, Plus, RotateCw, Search, User } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SiteHeader } from '@/components/site-header'
import { UploadDialog } from '@/features/uploads/upload-dialog'
import { useInfiniteScroll } from '@/hooks/use-infinite-scroll'
import { useAuthStore } from '@/stores/auth-store'
import { EmptyState } from '@/features/models/components/empty-state'
import { NoticeBar } from '@/features/models/components/notice-bar'
import { PageHead } from '@/features/models/components/page-head'
import { UnavailableState } from '@/features/models/components/unavailable-state'
import { formatRelativeTime } from '@/features/models/format'

import { activeDatasetFilterCount } from '../filters'
import { datasetPageQueryOptions } from '../queries'
import { DATASET_SORTS, resolveDatasetSort, type DatasetSearch, type DatasetSort } from '../search'
import { DatasetListLoading } from './dataset-list-loading'
import { DatasetListRow } from './dataset-list-row'

const routeApi = getRouteApi('/datasets/')

export function DatasetLibraryPage() {
  const { t, i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const search = routeApi.useSearch()
  const navigate = routeApi.useNavigate()
  const queryClient = useQueryClient()
  const [createOpen, setCreateOpen] = useState(false)
  const user = useAuthStore((state) => state.user)

  const filters = { q: search.q, task: search.task, mine: search.mine }
  const sort = resolveDatasetSort(search.sort)
  const activeCount = activeDatasetFilterCount(filters)

  const pageQueryOptions = datasetPageQueryOptions({
    q: search.q,
    task: search.task,
    sort,
    mine: Boolean(search.mine),
  })
  const {
    data,
    isPending,
    isError,
    isFetching,
    isFetchingNextPage,
    isFetchNextPageError,
    hasNextPage,
    fetchNextPage,
    refetch,
  } = useInfiniteQuery(pageQueryOptions)

  const pages = data?.pages
  const catalog = pages?.[0]
  const datasets = useMemo(() => pages?.flatMap((page) => page.datasets) ?? [], [pages])

  const totalDatasets = catalog?.total ?? 0
  const totalVersions = catalog?.version_total ?? 0
  const totalFormats = catalog?.format_total ?? 0
  const filteredTotal = catalog?.filtered_total ?? datasets.length
  const taskFacets = catalog?.facets?.task ?? []

  // Keep typing instant while the server query waits for the debounced URL.
  const [queryInput, setQueryInput] = useState(search.q ?? '')
  useEffect(() => {
    setQueryInput(search.q ?? '')
  }, [search.q])
  useEffect(() => {
    const next = queryInput.trim()
    const current = (search.q ?? '').trim()
    if (next === current) return
    const timer = window.setTimeout(() => {
      void navigate({
        search: (previous) => ({ ...previous, q: next || undefined }),
        replace: true,
        resetScroll: false,
      })
    }, 250)
    return () => window.clearTimeout(timer)
  }, [queryInput, search.q, navigate])

  const updateSearch = (patch: Partial<DatasetSearch>) => {
    // A search-param update is an in-place filter, not a page navigation;
    // keep the catalog's scroll position while the user types or toggles facets.
    void navigate({
      search: (previous) => ({ ...previous, ...patch }),
      replace: true,
      resetScroll: false,
    })
  }

  const clearQuery = () => {
    setQueryInput('')
    updateSearch({ q: undefined })
  }

  const resetFilters = () => {
    setQueryInput('')
    updateSearch({ q: undefined, task: undefined, mine: undefined })
  }

  const toggleMine = () => {
    if (!user) {
      void navigate({ to: '/sign-in', search: { redirect: '/datasets?mine=true' } })
      return
    }
    updateSearch({ mine: search.mine ? undefined : true })
  }

  const refreshCatalog = () => {
    void queryClient.resetQueries({ queryKey: pageQueryOptions.queryKey })
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  const sentinelRef = useInfiniteScroll<HTMLDivElement>({
    hasNextPage,
    isFetchingNextPage,
    fetchNextPage: () => fetchNextPage(),
    disabled: isFetchNextPageError,
  })

  const isRefreshing = isFetching && !isFetchingNextPage
  const catalogAvailable = catalog?.available === true

  return (
    <div className='ml-scope'>
      <SiteHeader />
      <main className='ml-main'>
        <div className='ml-container'>
          <PageHead
            kicker={t(search.mine ? 'datasets.kickerMine' : 'datasets.kicker')}
            title={t(search.mine ? 'datasets.titleMine' : 'datasets.title')}
            lead={t(search.mine ? 'datasets.leadMine' : 'datasets.lead')}
            notes={
              catalog?.available
                ? [
                    t('datasets.headNotes.datasets', { count: totalDatasets }),
                    t('datasets.headNotes.versions', { count: totalVersions }),
                    t('datasets.headNotes.formats', { count: totalFormats }),
                  ]
                : []
            }
            actions={
              <>
                {!search.mine ? (
                  <button
                    type='button'
                    className='ml-btn ml-btn-secondary'
                    onClick={toggleMine}
                  >
                    <User aria-hidden='true' />
                    {t('uploads.actions.myDatasets')}
                  </button>
                ) : null}
                {search.mine ? (
                  <button
                    type='button'
                    className='ml-btn ml-btn-primary'
                    onClick={() => {
                      if (!user) {
                        void navigate({ to: '/sign-in', search: { redirect: '/datasets?mine=true' } })
                        return
                      }
                      setCreateOpen(true)
                    }}
                  >
                    <Plus aria-hidden='true' />
                    {t('uploads.actions.createDataset')}
                  </button>
                ) : null}
                <button
                  type='button'
                  className='ml-btn ml-btn-secondary'
                  onClick={refreshCatalog}
                  disabled={isFetching}
                >
                  <RotateCw aria-hidden='true' />
                  {isRefreshing ? t('datasets.refreshing') : t('datasets.refresh')}
                </button>
              </>
            }
          />

          {isError && !isFetchNextPageError ? (
            <UnavailableState
              reason='API_ERROR'
              retryable
              namespace='datasets'
              onRetry={() => void refetch()}
            />
          ) : null}

          {catalog && !catalog.available ? (
            <UnavailableState
              reason={catalog.reason}
              retryable={catalog.retryable}
              namespace='datasets'
              onRetry={() => void refetch()}
            />
          ) : null}

          {catalogAvailable && catalog ? (
            <>
              {catalog.stale ? (
                <NoticeBar label={t('datasets.states.warning')} warning>
                  {t('datasets.states.stale', {
                    time: formatRelativeTime(catalog.generated_at, locale),
                  })}
                </NoticeBar>
              ) : null}

              <NoticeBar label={t('datasets.notice.label')}>
                {t('datasets.notice.text')}
              </NoticeBar>
            </>
          ) : null}

          {catalogAvailable || isPending ? (
            <>
              {taskFacets.length > 0 || search.task ? (
                <div
                  className='ds-chiprow'
                  role='group'
                  aria-label={t('datasets.filters.tasks')}
                >
                  <button
                    type='button'
                    className='ds-chip'
                    aria-pressed={!search.task}
                    onClick={() => updateSearch({ task: undefined })}
                  >
                    {t('datasets.filters.all')}
                  </button>
                  {taskFacets.map((facet) => (
                    <button
                      key={facet.value}
                      type='button'
                      className='ds-chip'
                      aria-pressed={search.task === facet.value}
                      onClick={() =>
                        updateSearch({
                          task: search.task === facet.value ? undefined : facet.value,
                        })
                      }
                    >
                      {facet.value}
                    </button>
                  ))}
                </div>
              ) : null}

              <div className='ds-toolbar'>
                <div className='ml-toolbar-left'>
                  <label className='ml-search'>
                    <Search aria-hidden='true' />
                    <input
                      type='search'
                      value={queryInput}
                      onChange={(event) => setQueryInput(event.target.value)}
                      placeholder={t('datasets.search.placeholder')}
                      aria-label={t('datasets.search.placeholder')}
                      autoComplete='off'
                    />
                    {queryInput ? (
                      <button
                        type='button'
                        className='ml-search-clear'
                        onClick={clearQuery}
                        aria-label={t('datasets.search.clear')}
                      >
                        ×
                      </button>
                    ) : null}
                  </label>
                  <span className='ml-result-line'>
                    {activeCount > 0 && totalDatasets > 0
                      ? t('datasets.results', {
                          count: filteredTotal,
                          total: totalDatasets,
                        })
                      : t('datasets.resultsAll', { count: totalDatasets })}
                  </span>
                  {activeCount > 0 ? (
                    <button
                      type='button'
                      className='ml-filter-reset'
                      onClick={resetFilters}
                    >
                      {t('datasets.filters.reset')}
                    </button>
                  ) : null}
                </div>

                <div className='ml-toolbar-actions'>
                  <div className='ml-select-wrap'>
                    <select
                      aria-label={t('datasets.sort.label')}
                      value={sort}
                      onChange={(event) => {
                        const value = event.target.value as DatasetSort
                        updateSearch({
                          sort: value === 'updated' ? undefined : value,
                        })
                      }}
                    >
                      {DATASET_SORTS.map((option) => (
                        <option key={option} value={option}>
                          {t(`datasets.sort.${option}`)}
                        </option>
                      ))}
                    </select>
                    <ChevronDown aria-hidden='true' />
                  </div>
                </div>
              </div>

              {catalogAvailable && catalog ? (
                filteredTotal > 0 ? (
                  <>
                    <div className='ds-list'>
                      {datasets.map((dataset, index) => (
                        <DatasetListRow
                          key={dataset.dataset}
                          dataset={dataset}
                          index={index}
                          mine={search.mine}
                        />
                      ))}
                    </div>

                    <div
                      ref={sentinelRef}
                      className='ml-list-footer'
                      aria-live='polite'
                    >
                      {isFetchingNextPage ? (
                        <span className='ml-list-loading'>
                          <span className='ml-list-spinner' aria-hidden='true' />
                          {t('datasets.pagination.loading')}
                        </span>
                      ) : isFetchNextPageError ? (
                        <div className='ml-list-error'>
                          <span>{t('datasets.pagination.error')}</span>
                          <button
                            type='button'
                            className='ml-btn ml-btn-secondary ml-btn-sm'
                            onClick={() => void fetchNextPage()}
                          >
                            {t('datasets.pagination.retry')}
                          </button>
                        </div>
                      ) : hasNextPage ? (
                        <button
                          type='button'
                          className='ml-btn ml-btn-secondary ml-btn-sm'
                          onClick={() => void fetchNextPage()}
                        >
                          {t('datasets.pagination.loadMore')}
                        </button>
                      ) : (
                        <span className='ml-list-done'>
                          {t('datasets.pagination.done', { count: filteredTotal })}
                        </span>
                      )}
                    </div>
                  </>
                ) : (
                  <EmptyState
                    filtered={activeCount > 0}
                    namespace='datasets'
                    onReset={resetFilters}
                  />
                )
              ) : (
                <DatasetListLoading />
              )}
            </>
          ) : null}
        </div>
      </main>

      <UploadDialog
        open={createOpen}
        kind='dataset'
        onClose={() => setCreateOpen(false)}
      />

      <footer className='ml-foot'>
        <div className='ml-container ml-foot-inner'>
          <span>© 2026 MedRouter</span>
          <span className='ml-mono'>{t('datasets.footer.source')}</span>
        </div>
      </footer>
    </div>
  )
}
