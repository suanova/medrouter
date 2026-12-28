import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SiteHeader } from '@/components/site-header'
import { selfQueryOptions } from '@/lib/auth-query'
import { useAuthStore } from '@/stores/auth-store'
import { fetchAuditLogs, type AuditKind } from './audit-api'

const PAGE_SIZE = 50
const KINDS: AuditKind[] = ['page_view', 'click', 'download', 'api']

function formatTimestamp(value: string, locale: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'
  return new Intl.DateTimeFormat(locale === 'zh' ? 'zh-CN' : 'en-US', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).format(date)
}

// The table displays times in the browser's local timezone, and the date
// inputs pick calendar days in that same timezone. Send RFC3339 instants for
// local midnight (and the next local day for the exclusive upper bound) so the
// server's comparison matches the displayed day across time zones and DST.
function localDayBoundary(day: string, offsetDays: number): string {
  if (!day) return ''
  const [year, month, date] = day.split('-').map(Number)
  if (!year || !month || !date) return ''
  const boundary = new Date(year, month - 1, date + offsetDays, 0, 0, 0, 0)
  return Number.isNaN(boundary.getTime()) ? '' : boundary.toISOString()
}

export function AuditPage() {
  const { t, i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const storedUser = useAuthStore((state) => state.user)
  const { data: fetchedUser } = useQuery(selfQueryOptions)
  const user = storedUser ?? fetchedUser ?? null

  const [userId, setUserId] = useState('')
  const [kind, setKind] = useState('')
  const [query, setQuery] = useState('')
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const [page, setPage] = useState(1)
  const [applied, setApplied] = useState({
    user_id: '',
    kind: '',
    q: '',
    from: '',
    to: '',
    page: 1,
  })

  const auditQuery = useQuery({
    queryKey: ['admin', 'audit-logs', applied],
    queryFn: () => fetchAuditLogs({ ...applied, page_size: PAGE_SIZE }),
    enabled: Boolean(user && user.role >= 100),
    placeholderData: (previous) => previous,
  })

  if (!user) return null

  const isAdmin = user.role >= 100
  const data = auditQuery.data
  const totalPages = data ? Math.max(1, Math.ceil(data.total / data.page_size)) : 1
  const applyFilters = () => {
    setPage(1)
    setApplied({
      user_id: userId,
      kind,
      q: query,
      from: localDayBoundary(from, 0),
      to: localDayBoundary(to, 1),
      page: 1,
    })
  }
  const goToPage = (next: number) => {
    setPage(next)
    setApplied((current) => ({ ...current, page: next }))
  }

  return (
    <div className='min-h-svh bg-background'>
      <SiteHeader />
      <main className='mx-auto w-full max-w-[1440px] px-[18px] pb-16 pt-8 sm:px-12'>
        <h1 className='text-3xl font-bold tracking-tight sm:text-[40px]'>
          {t('audit.title')}
        </h1>
        <p className='mt-3 text-sm text-muted-foreground'>{t('audit.lead')}</p>

        {!isAdmin ? (
          <p className='mt-8 rounded-[14px] border bg-card p-6 text-sm text-muted-foreground'>
            {t('audit.forbidden')}
          </p>
        ) : (
          <>
            <form
              className='mt-6 flex flex-wrap items-end gap-3 rounded-[14px] border bg-card p-4'
              onSubmit={(event) => {
                event.preventDefault()
                applyFilters()
              }}
            >
              <label className='flex flex-col gap-1 text-xs text-muted-foreground'>
                {t('audit.filters.userId')}
                <input
                  value={userId}
                  onChange={(event) => setUserId(event.target.value)}
                  inputMode='numeric'
                  className='h-9 w-24 rounded-md border bg-background px-2 text-sm text-foreground'
                />
              </label>
              <label className='flex flex-col gap-1 text-xs text-muted-foreground'>
                {t('audit.filters.kind')}
                <select
                  value={kind}
                  onChange={(event) => setKind(event.target.value)}
                  className='h-9 rounded-md border bg-background px-2 text-sm text-foreground'
                >
                  <option value=''>{t('audit.filters.allKinds')}</option>
                  {KINDS.map((value) => (
                    <option key={value} value={value}>
                      {t(`audit.kinds.${value}`)}
                    </option>
                  ))}
                </select>
              </label>
              <label className='flex flex-col gap-1 text-xs text-muted-foreground'>
                {t('audit.filters.query')}
                <input
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                  placeholder={t('audit.filters.queryPlaceholder')}
                  className='h-9 w-56 rounded-md border bg-background px-2 text-sm text-foreground'
                />
              </label>
              <label className='flex flex-col gap-1 text-xs text-muted-foreground'>
                {t('audit.filters.from')}
                <input
                  type='date'
                  value={from}
                  onChange={(event) => setFrom(event.target.value)}
                  className='h-9 rounded-md border bg-background px-2 text-sm text-foreground'
                />
              </label>
              <label className='flex flex-col gap-1 text-xs text-muted-foreground'>
                {t('audit.filters.to')}
                <input
                  type='date'
                  value={to}
                  onChange={(event) => setTo(event.target.value)}
                  className='h-9 rounded-md border bg-background px-2 text-sm text-foreground'
                />
              </label>
              <button
                type='submit'
                className='h-9 rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground'
              >
                {t('audit.filters.apply')}
              </button>
              <span className='ml-auto text-xs text-muted-foreground'>
                {t('audit.total', { count: data?.total ?? 0 })}
              </span>
            </form>

            <div className='mt-4 overflow-x-auto rounded-[14px] border bg-card'>
              <table className='w-full min-w-[960px] text-left text-sm'>
                <thead className='border-b bg-secondary/70 text-xs text-secondary-foreground'>
                  <tr>
                    <th className='px-4 py-3 font-medium'>{t('audit.columns.time')}</th>
                    <th className='px-4 py-3 font-medium'>{t('audit.columns.user')}</th>
                    <th className='px-4 py-3 font-medium'>{t('audit.columns.kind')}</th>
                    <th className='px-4 py-3 font-medium'>{t('audit.columns.request')}</th>
                    <th className='px-4 py-3 font-medium'>{t('audit.columns.status')}</th>
                    <th className='px-4 py-3 font-medium'>{t('audit.columns.duration')}</th>
                    <th className='px-4 py-3 font-medium'>{t('audit.columns.ip')}</th>
                  </tr>
                </thead>
                <tbody className='divide-y'>
                  {auditQuery.isError ? (
                    <tr>
                      <td colSpan={7} className='px-4 py-6 text-center text-muted-foreground'>
                        {t('audit.loadFailed')}
                      </td>
                    </tr>
                  ) : auditQuery.isPending ? (
                    <tr>
                      <td colSpan={7} className='px-4 py-6 text-center text-muted-foreground'>
                        {t('audit.loading')}
                      </td>
                    </tr>
                  ) : (data?.items ?? []).length === 0 ? (
                    <tr>
                      <td colSpan={7} className='px-4 py-6 text-center text-muted-foreground'>
                        {t('audit.empty')}
                      </td>
                    </tr>
                  ) : (
                    (data?.items ?? []).map((item) => (
                      <tr key={item.id} className='align-top'>
                        <td className='whitespace-nowrap px-4 py-3 text-xs text-muted-foreground'>
                          {formatTimestamp(item.created_at, locale)}
                        </td>
                        <td className='whitespace-nowrap px-4 py-3'>
                          {item.username
                            ? `${item.username}${item.user_id ? ` (#${item.user_id})` : ''}`
                            : t('audit.anonymous')}
                        </td>
                        <td className='whitespace-nowrap px-4 py-3 text-xs'>
                          <span className='rounded-full border px-2 py-0.5'>
                            {t(`audit.kinds.${item.kind}`)}
                          </span>
                        </td>
                        <td className='px-4 py-3'>
                          <div className='flex flex-wrap items-center gap-2'>
                            {item.method ? (
                              <span className='rounded bg-muted px-1.5 py-0.5 font-mono text-[11px]'>
                                {item.method}
                              </span>
                            ) : null}
                            <span className='break-all font-mono text-xs'>{item.path}</span>
                          </div>
                          {item.target ? (
                            <p className='mt-1 break-all text-xs text-muted-foreground'>
                              {item.target}
                            </p>
                          ) : null}
                        </td>
                        <td className='whitespace-nowrap px-4 py-3 font-mono text-xs'>
                          {item.status || '—'}
                        </td>
                        <td className='whitespace-nowrap px-4 py-3 font-mono text-xs'>
                          {item.duration_ms ? `${item.duration_ms}ms` : '—'}
                        </td>
                        <td className='whitespace-nowrap px-4 py-3 font-mono text-xs'>
                          {item.ip || '—'}
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>

            <div className='mt-4 flex items-center justify-end gap-3 text-sm'>
              <button
                type='button'
                disabled={page <= 1}
                onClick={() => goToPage(page - 1)}
                className='rounded-md border px-3 py-1.5 disabled:opacity-50'
              >
                {t('audit.pagination.prev')}
              </button>
              <span className='text-xs text-muted-foreground'>
                {t('audit.pagination.page', { page, total: totalPages })}
              </span>
              <button
                type='button'
                disabled={page >= totalPages}
                onClick={() => goToPage(page + 1)}
                className='rounded-md border px-3 py-1.5 disabled:opacity-50'
              >
                {t('audit.pagination.next')}
              </button>
            </div>
          </>
        )}
      </main>
    </div>
  )
}
