import { getRouteApi } from '@tanstack/react-router'
import { useInfiniteQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, RotateCw, User } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SiteHeader } from '@/components/site-header'
import { UploadDialog } from '@/features/uploads/upload-dialog'
import { useInfiniteScroll } from '@/hooks/use-infinite-scroll'
import { useAuthStore } from '@/stores/auth-store'

import {
  activeFilterCount,
  hasFacet,
  selectedValues,
  type FacetKey,
  type FacetValue,
  type Facets,
  type ModelFilterState,
} from '../filters'
import { formatRelativeTime } from '../format'
import { modelPageQueryOptions } from '../queries'
import { resolveSort, type ModelSearch } from '../search'
import type { ModelFacets } from '../types'
import { CatalogLoading } from './loading-states'
import { CatalogToolbar } from './catalog-toolbar'
import { EmptyState } from './empty-state'
import { FilterSidebar } from './filter-sidebar'
import { ModelCard } from './model-card'
import { NoticeBar } from './notice-bar'
import { PageHead } from './page-head'
import { UnavailableState } from './unavailable-state'

const routeApi = getRouteApi('/models/')

// mergeFacets turns the server facet payload into the sidebar's fixed shape.
// Every response (not only the first page) carries facets, so a cached or
// partial payload still renders safely.
function mergeFacets(server: ModelFacets | undefined): Facets {
  const facets = {
    department: [],
    evidence: [],
    modality: [],
    task: [],
    license: [],
  } as Facets
  if (!server) return facets
  for (const key of Object.keys(facets) as FacetKey[]) {
    const values = server[key]
    if (values) facets[key] = values as FacetValue[]
  }
  return facets
}

export function ModelLibraryPage() {
  const { t, i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const search = routeApi.useSearch()
  const navigate = routeApi.useNavigate()
  const queryClient = useQueryClient()
  const [filtersOpen, setFiltersOpen] = useState(false)
  const [createOpen, setCreateOpen] = useState(false)
  const user = useAuthStore((state) => state.user)

  const filters: ModelFilterState = useMemo(
    () => ({
      q: search.q,
      department: search.department,
      modality: search.modality,
      task: search.task,
      evidence: search.evidence,
      license: search.license,
      mine: search.mine,
    }),
    [
      search.q,
      search.department,
      search.modality,
      search.task,
      search.evidence,
      search.license,
      search.mine,
    ]
  )
  const sort = resolveSort(search.sort)
  const activeCount = activeFilterCount(filters)

  const pageQueryOptions = modelPageQueryOptions({
    q: search.q,
    department: search.department,
    modality: search.modality,
    task: search.task,
    evidence: search.evidence,
    license: search.license,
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
  const models = useMemo(() => pages?.flatMap((page) => page.models) ?? [], [pages])
  const facets = useMemo(() => mergeFacets(catalog?.facets), [catalog?.facets])

  const totalModels = catalog?.total ?? 0
  const totalVersions = catalog?.version_total ?? 0
  const totalProfiles = catalog?.profile_total ?? 0
  const filteredTotal = catalog?.filtered_total ?? models.length

  // The search box stays responsive while the URL (and therefore the server
  // query) is debounced, so typing never fires a page reset per keystroke.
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

  const updateSearch = (patch: Partial<ModelSearch>) => {
    // A search-param update is an in-place filter, not a page navigation;
    // keep the catalog's scroll position while the user types or toggles facets.
    void navigate({
      search: (previous) => ({ ...previous, ...patch }),
      replace: true,
      resetScroll: false,
    })
  }

  const setFacet = (key: FacetKey, values: string[]) => {
    const patch: Partial<ModelSearch> = {}
    patch[key] = values.length > 0 ? values : undefined
    updateSearch(patch)
  }

  // Toggling is the multi-select primitive: clicking a selected option removes
  // it, clicking an unselected one adds it, and a facet leaves the URL only
  // when its last value is gone.
  const toggleFacet = (key: FacetKey, value: string) => {
    const current = selectedValues(filters[key])
    setFacet(
      key,
      current.includes(value)
        ? current.filter((item) => item !== value)
        : [...current, value]
    )
  }

  const clearFacetValue = (key: FacetKey, value: string) => {
    setFacet(key, selectedValues(filters[key]).filter((item) => item !== value))
  }

  const clearFacet = (key: FacetKey) => setFacet(key, [])

  const clearQuery = () => {
    setQueryInput('')
    updateSearch({ q: undefined })
  }

  const resetFilters = () => {
    setQueryInput('')
    updateSearch({
      q: undefined,
      department: undefined,
      modality: undefined,
      task: undefined,
      evidence: undefined,
      license: undefined,
      mine: undefined,
    })
  }

  const toggleMine = () => {
    if (!user) {
      void navigate({ to: '/sign-in', search: { redirect: '/models?mine=true' } })
      return
    }
    updateSearch({ mine: search.mine ? undefined : true })
  }

  // Refresh drops every loaded page and starts again from the first page,
  // because cursors from the old snapshot should not be reused.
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
            kicker={t(search.mine ? 'models.kickerMine' : 'models.kicker')}
            title={t(search.mine ? 'models.titleMine' : 'models.title')}
            lead={t(search.mine ? 'models.leadMine' : 'models.lead')}
            notes={
              catalog?.available
                ? [
                    t('models.headNotes.models', { count: totalModels }),
                    t('models.headNotes.versions', { count: totalVersions }),
                    ...(!filters.mine && catalog.profiles_available
                      ? [
                          t('models.headNotes.profiles', {
                            count: totalProfiles,
                          }),
                        ]
                      : []),
                  ]
                : []
            }
            actions={
              <>
                {!search.mine ? (
                  <button
                    type='button'
                    className='ml-btn ml-btn-primary'
                    onClick={toggleMine}
                  >
                    <User aria-hidden='true' />
                    {t('uploads.actions.myModels')}
                  </button>
                ) : null}
                {search.mine ? (
                  <button
                    type='button'
                    className='ml-btn ml-btn-primary'
                    onClick={() => {
                      if (!user) {
                        void navigate({ to: '/sign-in', search: { redirect: '/models?mine=true' } })
                        return
                      }
                      setCreateOpen(true)
                    }}
                  >
                    <Plus aria-hidden='true' />
                    {t('uploads.actions.createModel')}
                  </button>
                ) : null}
                <button
                  type='button'
                  className='ml-btn ml-btn-secondary'
                  onClick={refreshCatalog}
                  disabled={isFetching}
                >
                  <RotateCw aria-hidden='true' />
                  {isRefreshing ? t('models.refreshing') : t('models.refresh')}
                </button>
              </>
            }
          />

          {isError && !isFetchNextPageError ? (
            <UnavailableState
              reason='API_ERROR'
              retryable
              onRetry={() => void refetch()}
            />
          ) : null}

          {catalog && !catalog.available ? (
            <UnavailableState
              reason={catalog.reason}
              retryable={catalog.retryable}
              onRetry={() => void refetch()}
            />
          ) : null}

          {catalogAvailable && catalog ? (
            <>
              {catalog.stale ? (
                <NoticeBar label={t('models.states.warning')} warning>
                  {t('models.states.stale', {
                    time: formatRelativeTime(catalog.generated_at, locale),
                  })}
                </NoticeBar>
              ) : null}

              {!catalog.profiles_available ? (
                <NoticeBar label={t('models.states.warning')} warning>
                  {t('models.states.profileUnavailable')}
                </NoticeBar>
              ) : null}

              <NoticeBar label={t('models.notice.label')}>
                {t('models.notice.text')}
              </NoticeBar>
            </>
          ) : null}

          {catalogAvailable || isPending ? (
            <div className='ml-catalog-shell'>
              {hasFacet(facets) || activeCount > 0 ? (
                <FilterSidebar
                  facets={facets}
                  filters={filters}
                  open={filtersOpen}
                  onToggle={toggleFacet}
                  onClear={clearFacet}
                  onReset={resetFilters}
                  onClose={() => setFiltersOpen(false)}
                />
              ) : null}

              <div className='ml-catalog-main'>
                <CatalogToolbar
                  query={queryInput}
                  onQueryChange={setQueryInput}
                  resultCount={filteredTotal}
                  total={totalModels}
                  filtered={activeCount > 0}
                  activeCount={activeCount}
                  filters={filters}
                  onClearQuery={clearQuery}
                  onClearFacet={clearFacetValue}
                  onReset={resetFilters}
                  sort={sort}
                  onSortChange={(value) =>
                    updateSearch({ sort: value === 'featured' ? undefined : value })
                  }
                  filtersOpen={filtersOpen}
                  onToggleFilters={() => setFiltersOpen((open) => !open)}
                />

                {catalogAvailable && catalog ? (
                  <>
                    {filteredTotal > 0 ? (
                      <>
                        <div className='ml-model-grid'>
                          {models.map((model) => (
                            <ModelCard key={model.model} model={model} mine={search.mine} />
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
                              {t('models.pagination.loading')}
                            </span>
                          ) : isFetchNextPageError ? (
                            <div className='ml-list-error'>
                              <span>{t('models.pagination.error')}</span>
                              <button
                                type='button'
                                className='ml-btn ml-btn-secondary ml-btn-sm'
                                onClick={() => void fetchNextPage()}
                              >
                                {t('models.pagination.retry')}
                              </button>
                            </div>
                          ) : hasNextPage ? (
                            <button
                              type='button'
                              className='ml-btn ml-btn-secondary ml-btn-sm'
                              onClick={() => void fetchNextPage()}
                            >
                              {t('models.pagination.loadMore')}
                            </button>
                          ) : (
                            <span className='ml-list-done'>
                              {t('models.pagination.done', { count: filteredTotal })}
                            </span>
                          )}
                        </div>
                      </>
                    ) : (
                      <EmptyState filtered={activeCount > 0} onReset={resetFilters} />
                    )}

                    <p className='ml-grid-note'>{t('models.gridNote')}</p>
                  </>
                ) : (
                  <CatalogLoading />
                )}
              </div>
            </div>
          ) : null}
        </div>
      </main>

      <UploadDialog
        open={createOpen}
        kind='model'
        onClose={() => setCreateOpen(false)}
      />

      <footer className='ml-foot'>
        <div className='ml-container ml-foot-inner'>
          <span>© 2026 MedRouter</span>
          <span className='ml-mono'>{t('models.footer.source')}</span>
        </div>
      </footer>
    </div>
  )
}
