import { Link } from '@tanstack/react-router'
import { ArrowLeft, Check, Copy, Handshake } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { StarButton } from '@/features/favorites/star-button'
import { basePath } from '@/lib/base-path'
import { useAuthStore } from '@/stores/auth-store'

import { formatRelativeTime, initials } from '../format'
import { isCommercialLicense, modelDescription } from '../labels'
import type { ModelDetail } from '../types'
import { LicenseInquiryDialog } from './license-inquiry-dialog'

// signInReturnPath keeps the current path and query so signing in from the
// licence button returns to the same model page.
function signInReturnPath(): string {
  const pathname = window.location.pathname
  const sitePath =
    basePath && pathname.startsWith(basePath)
      ? pathname.slice(basePath.length) || '/'
      : pathname || '/'
  return sitePath + window.location.search
}

interface DetailHeaderProps {
  detail: ModelDetail
  copied: boolean
  onCopy: () => void
  mine?: boolean
}

export function DetailHeader({ detail, copied, onCopy, mine }: DetailHeaderProps) {
  const { t, i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const user = useAuthStore((state) => state.user)
  const [inquiryOpen, setInquiryOpen] = useState(false)
  const commercial = isCommercialLicense(detail.license)
  const mark =
    detail.publisher_initials || initials(detail.publisher, detail.display_name)
  const meta = [
    t('models.detail.meta.updated', {
      time: formatRelativeTime(detail.updated_at, locale),
    }),
    detail.license
      ? t('models.detail.meta.license', { license: detail.license })
      : null,
    detail.usage_boundary
      ? `${t('models.fields.usage')} · ${detail.usage_boundary}`
      : null,
    t('models.detail.meta.versions', { count: detail.version_count }),
  ].filter((value): value is string => Boolean(value))

  return (
    <>
      <nav className='ml-crumbs' aria-label={t('models.detail.crumbs')}>
        <Link to='/models' search={mine ? { mine: true } : undefined}>
          {t(mine ? 'models.detail.allModelsMine' : 'models.detail.allModels')}
        </Link>
        <span className='ml-sep'>/</span>
        <span>{detail.publisher || t('models.cards.unknownPublisher')}</span>
        <span className='ml-sep'>/</span>
        <span className='ml-current'>{detail.display_name}</span>
      </nav>

      <div className='ml-detail-head'>
        <div className='ml-detail-head-main'>
          <div className='ml-detail-org'>
            <span className='ml-org-mark' aria-hidden='true'>
              {mark}
            </span>
            <span>{detail.publisher || t('models.cards.unknownPublisher')}</span>
          </div>
          <h1 className='ml-detail-title'>{detail.display_name}</h1>
          <p className='ml-detail-desc'>{modelDescription(detail, t)}</p>
          <div className='ml-detail-meta'>
            {meta.map((item) => (
              <span key={item}>{item}</span>
            ))}
          </div>
        </div>

        <div className='ml-detail-actions'>
          <Link
            to='/models'
            search={mine ? { mine: true } : undefined}
            className='ml-btn ml-btn-secondary'
          >
            <ArrowLeft aria-hidden='true' />
            {t(mine ? 'models.detail.backMine' : 'models.detail.back')}
          </Link>
          <StarButton kind='model' name={detail.model} />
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
            {copied ? t('models.detail.copied') : t('models.detail.copy')}
          </button>
        </div>
      </div>

      {inquiryOpen ? (
        <LicenseInquiryDialog
          kind='model'
          name={detail.model}
          displayName={detail.display_name}
          publisher={detail.publisher}
          onClose={() => setInquiryOpen(false)}
        />
      ) : null}
    </>
  )
}
