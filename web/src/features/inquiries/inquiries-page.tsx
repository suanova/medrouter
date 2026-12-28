import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SiteHeader } from '@/components/site-header'
import { selfQueryOptions } from '@/lib/auth-query'
import { useAuthStore } from '@/stores/auth-store'

import { fetchLicenseInquiries } from './inquiries-api'

const PAGE_SIZE = 50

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

// LicenseInquiriesPage lists the commercial licence inquiries submitted from
// model and dataset detail pages. Mirrors the audit log page: only
// administrators can load the data (the server enforces root access as well).
export function LicenseInquiriesPage() {
  const { t, i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const storedUser = useAuthStore((state) => state.user)
  const { data: fetchedUser } = useQuery(selfQueryOptions)
  const user = storedUser ?? fetchedUser ?? null
  const [page, setPage] = useState(1)

  const isAdmin = Boolean(user && user.role >= 100)
  const inquiriesQuery = useQuery({
    queryKey: ['admin', 'license-inquiries', page],
    queryFn: () => fetchLicenseInquiries(page, PAGE_SIZE),
    enabled: isAdmin,
    placeholderData: (previous) => previous,
  })

  if (!user) return null

  const data = inquiriesQuery.data
  const totalPages = data
    ? Math.max(1, Math.ceil(data.total / data.limit))
    : 1
  const rows = data?.inquiries ?? []

  return (
    <div className='min-h-svh bg-background'>
      <SiteHeader />
      <main className='mx-auto w-full max-w-[1440px] px-[18px] pb-16 pt-8 sm:px-12'>
        <h1 className='text-3xl font-bold tracking-tight sm:text-[40px]'>
          {t('licenseInquiries.title')}
        </h1>
        <p className='mt-3 text-sm text-muted-foreground'>
          {t('licenseInquiries.lead')}
        </p>

        {!isAdmin ? (
          <p className='mt-8 rounded-[14px] border bg-card p-6 text-sm text-muted-foreground'>
            {t('licenseInquiries.forbidden')}
          </p>
        ) : (
          <>
            <div className='mt-6 flex flex-wrap items-center gap-3'>
              <button
                type='button'
                onClick={() => void inquiriesQuery.refetch()}
                disabled={inquiriesQuery.isFetching}
                className='inline-flex h-10 items-center gap-2 rounded-lg border bg-card px-4 text-sm hover:bg-muted disabled:opacity-50'
              >
                <RefreshCw
                  aria-hidden='true'
                  className={`h-4 w-4 ${inquiriesQuery.isFetching ? 'animate-spin' : ''}`}
                />
                {t('licenseInquiries.refresh')}
              </button>
              <span className='ml-auto text-xs text-muted-foreground'>
                {t('licenseInquiries.total', { count: data?.total ?? 0 })}
              </span>
            </div>

            <div className='mt-4 overflow-x-auto rounded-[14px] border bg-card'>
              <table className='w-full min-w-[1140px] text-left text-sm'>
                <thead className='border-b bg-secondary/70 text-xs text-secondary-foreground'>
                  <tr>
                    <th className='px-4 py-3 font-medium'>
                      {t('licenseInquiries.columns.time')}
                    </th>
                    <th className='px-4 py-3 font-medium'>
                      {t('licenseInquiries.columns.type')}
                    </th>
                    <th className='px-4 py-3 font-medium'>
                      {t('licenseInquiries.columns.name')}
                    </th>
                    <th className='px-4 py-3 font-medium'>
                      {t('licenseInquiries.columns.user')}
                    </th>
                    <th className='px-4 py-3 font-medium'>
                      {t('licenseInquiries.columns.organization')}
                    </th>
                    <th className='px-4 py-3 font-medium'>
                      {t('licenseInquiries.columns.contact')}
                    </th>
                    <th className='px-4 py-3 font-medium'>
                      {t('licenseInquiries.columns.purpose')}
                    </th>
                    <th className='px-4 py-3 font-medium'>
                      {t('licenseInquiries.columns.status')}
                    </th>
                  </tr>
                </thead>
                <tbody className='divide-y'>
                  {inquiriesQuery.isError ? (
                    <tr>
                      <td
                        colSpan={8}
                        className='px-4 py-6 text-center text-muted-foreground'
                      >
                        {t('licenseInquiries.loadFailed')}
                      </td>
                    </tr>
                  ) : inquiriesQuery.isPending ? (
                    <tr>
                      <td
                        colSpan={8}
                        className='px-4 py-6 text-center text-muted-foreground'
                      >
                        {t('licenseInquiries.loading')}
                      </td>
                    </tr>
                  ) : rows.length === 0 ? (
                    <tr>
                      <td
                        colSpan={8}
                        className='px-4 py-6 text-center text-muted-foreground'
                      >
                        {t('licenseInquiries.empty')}
                      </td>
                    </tr>
                  ) : (
                    rows.map((item) => (
                      <tr key={item.id} className='align-top'>
                        <td className='whitespace-nowrap px-4 py-3 text-xs text-muted-foreground'>
                          {formatTimestamp(item.created_at, locale)}
                        </td>
                        <td className='whitespace-nowrap px-4 py-3 text-xs'>
                          <span className='rounded-full border px-2 py-0.5'>
                            {t(`licenseInquiries.types.${item.resource_type}`, {
                              defaultValue: item.resource_type,
                            })}
                          </span>
                        </td>
                        <td className='px-4 py-3'>
                          {item.resource_type === 'dataset' ? (
                            <Link
                              to='/datasets/$name'
                              params={{ name: item.name }}
                              className='font-medium hover:underline'
                            >
                              {item.name}
                            </Link>
                          ) : (
                            <Link
                              to='/models/$name'
                              params={{ name: item.name }}
                              className='font-medium hover:underline'
                            >
                              {item.name}
                            </Link>
                          )}
                          <p className='mt-1 text-xs text-muted-foreground'>
                            {item.publisher || '—'}
                          </p>
                        </td>
                        <td className='whitespace-nowrap px-4 py-3'>
                          {item.username
                            ? `${item.username}${item.user_id ? ` (#${item.user_id})` : ''}`
                            : `#${item.user_id}`}
                        </td>
                        <td className='px-4 py-3'>
                          {item.organization || '—'}
                        </td>
                        <td className='break-all px-4 py-3 font-mono text-xs'>
                          {item.contact || '—'}
                        </td>
                        <td className='max-w-[320px] whitespace-pre-wrap break-words px-4 py-3 text-xs'>
                          {item.purpose || '—'}
                        </td>
                        <td className='whitespace-nowrap px-4 py-3 text-xs'>
                          <span className='rounded-full border px-2 py-0.5'>
                            {t(`licenseInquiries.status.${item.status}`, {
                              defaultValue: item.status,
                            })}
                          </span>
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
                onClick={() => setPage((current) => Math.max(1, current - 1))}
                className='rounded-md border px-3 py-1.5 disabled:opacity-50'
              >
                {t('licenseInquiries.pagination.prev')}
              </button>
              <span className='text-xs text-muted-foreground'>
                {t('licenseInquiries.pagination.page', {
                  page,
                  total: totalPages,
                })}
              </span>
              <button
                type='button'
                disabled={page >= totalPages}
                onClick={() => setPage((current) => current + 1)}
                className='rounded-md border px-3 py-1.5 disabled:opacity-50'
              >
                {t('licenseInquiries.pagination.next')}
              </button>
            </div>
          </>
        )}
      </main>
    </div>
  )
}