import { Link } from '@tanstack/react-router'
import { ArrowLeft, Check, Copy, Handshake } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { StarButton } from '@/features/favorites/star-button'
import { isCommercialLicense } from '@/features/models/labels'
import { LicenseInquiryDialog } from '@/features/models/components/license-inquiry-dialog'
import { formatRelativeTime, initials } from '@/features/models/format'
import { basePath } from '@/lib/base-path'
import { useAuthStore } from '@/stores/auth-store'

import { datasetDescription } from '../labels'
import type { DatasetDetail } from '../types'

// signInReturnPath keeps the current path and query so signing in from the
// licence button returns to the same dataset page.
function signInReturnPath(): string {
  const pathname = window.location.pathname
  const sitePath =
    basePath && pathname.startsWith(basePath)
      ? pathname.slice(basePath.length) || '/'
      : pathname || '/'
  return sitePath + window.location.search
}

interface DatasetDetailHeaderProps {
  detail: DatasetDetail
  copied: boolean
  onCopy: () => void
  mine?: boolean
}

export function DatasetDetailHeader({
  detail,
  copied,
  onCopy,
  mine,
}: DatasetDetailHeaderProps) {
  const { t, i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const user = useAuthStore((state) => state.user)
  const [inquiryOpen, setInquiryOpen] = useState(false)
  const commercial = isCommercialLicense(detail.license)
  const mark =
    detail.publisher_initials || initials(detail.publisher, detail.display_name)
  const meta = [
    t('datasets.detail.meta.updated', {
      time: formatRelativeTime(detail.updated_at, locale),
    }),
    detail.license
      ? t('datasets.detail.meta.license', { license: detail.license })
      : null,
    detail.format
      ? t('datasets.detail.meta.format', { format: detail.format })
      : null,
    t('datasets.detail.meta.versions', { count: detail.version_count }),
  ].filter((value): value is string => Boolean(value))

  return (
    <>
      <nav className='ml-crumbs' aria-label={t('datasets.detail.crumbs')}>
        <Link to='/datasets' search={mine ? { mine: true } : undefined}>
          {t(mine ? 'datasets.detail.allDatasetsMine' : 'datasets.detail.allDatasets')}
        </Link>
        <span className='ml-sep'>/</span>
        <span>{detail.publisher || t('datasets.cards.unknownPublisher')}</span>
        <span className='ml-sep'>/</span>
        <span className='ml-current'>{detail.display_name}</span>
      </nav>

      <div className='ml-detail-head'>
        <div className='ml-detail-head-main'>
          <div className='ml-detail-org'>
            <span className='ml-org-mark' aria-hidden='true'>
              {mark}
            </span>
            <span>{detail.publisher || t('datasets.cards.unknownPublisher')}</span>
          </div>
          <h1 className='ml-detail-title'>{detail.display_name}</h1>
          <p className='ml-detail-desc'>{datasetDescription(detail, locale, t)}</p>
          <div className='ml-detail-meta'>
            {meta.map((item) => (
              <span key={item}>{item}</span>
            ))}
          </div>
          {detail.studio_ready ? null : (
            <p className='ds-not-ready-note'>{t('datasets.detail.studioNotReady')}</p>
          )}
        </div>

        <div className='ml-detail-actions'>
          <Link
            to='/datasets'
            search={mine ? { mine: true } : undefined}
            className='ml-btn ml-btn-secondary'
          >
            <ArrowLeft aria-hidden='true' />
            {t(mine ? 'datasets.detail.backMine' : 'datasets.detail.back')}
          </Link>
          <StarButton kind='dataset' name={detail.dataset} />
          {commercial ? (
            user ? (
              <button
                type='button'
                className='ml-btn ml-btn-primary'
                onClick={() => setInquiryOpen(true)}
              >
                <Handshake aria-hidden='true' />
                {t('licenseInquiry.button')}
              </button>
            ) : (
              <Link
                to='/sign-in'
                search={{ redirect: signInReturnPath() }}
                className='ml-btn ml-btn-primary'
              >
                <Handshake aria-hidden='true' />
                {t('licenseInquiry.button')}
              </Link>
            )
          ) : null}
          <button
            type='button'
            className={commercial ? 'ml-btn ml-btn-secondary' : 'ml-btn ml-btn-primary'}
            onClick={onCopy}
          >
            {copied ? <Check aria-hidden='true' /> : <Copy aria-hidden='true' />}
            {copied ? t('datasets.detail.copied') : t('datasets.detail.copy')}
          </button>
        </div>
      </div>

      {inquiryOpen ? (
        <LicenseInquiryDialog
          kind='dataset'
          name={detail.dataset}
          displayName={detail.display_name}
          publisher={detail.publisher}
          onClose={() => setInquiryOpen(false)}
        />
      ) : null}
    </>
  )
}
