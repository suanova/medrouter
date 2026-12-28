import { useMutation } from '@tanstack/react-query'
import { Loader2, Send, X } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { apiErrorMessage } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { createLicenseInquiry } from '../api'
import { isValidInquiryContact } from '../labels'
import type { ModelDetail } from '../types'

const ORG_MAX = 200
const CONTACT_MAX = 200
const PURPOSE_MAX = 2000

interface LicenseInquiryDialogProps {
  detail: ModelDetail
  onClose: () => void
}

// LicenseInquiryDialog collects the details needed to forward a commercial
// licence request to the platform operator and the publisher. It stays a
// plain form: the server stores the lead and does the forwarding, so no
// contact information is published on the page.
export function LicenseInquiryDialog({ detail, onClose }: LicenseInquiryDialogProps) {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.user)
  const [organization, setOrganization] = useState('')
  const [contact, setContact] = useState(() => user?.email || user?.phone || '')
  const [purpose, setPurpose] = useState('')

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [onClose])

  const submit = useMutation({
    mutationFn: () =>
      createLicenseInquiry(detail.model, {
        organization: organization.trim(),
        contact: contact.trim(),
        purpose: purpose.trim(),
      }),
    onSuccess: () => {
      toast.success(t('models.detail.inquiry.success'))
      onClose()
    },
    onError: (error) => {
      toast.error(apiErrorMessage(error) ?? t('models.detail.inquiry.failed'))
    },
  })

  const contactValue = contact.trim()
  const contactInvalid = contactValue.length > 0 && !isValidInquiryContact(contactValue)
  const disabled =
    !contactValue || contactInvalid || !purpose.trim() || submit.isPending

  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (disabled) return
    submit.mutate()
  }

  return (
    <div
      className='ml-inquiry-backdrop'
      role='presentation'
      onClick={(event) => {
        if (event.target === event.currentTarget && !submit.isPending) onClose()
      }}
    >
      <div
        className='ml-inquiry-dialog'
        role='dialog'
        aria-modal='true'
        aria-label={t('models.detail.inquiry.title')}
      >
        <header className='ml-inquiry-head'>
          <div>
            <p className='ml-inquiry-kicker'>{t('models.detail.inquiry.kicker')}</p>
            <h2>{t('models.detail.inquiry.title')}</h2>
            <p className='ml-inquiry-sub'>
              {t('models.detail.inquiry.subtitle', {
                model: detail.display_name || detail.model,
                publisher: detail.publisher || t('models.cards.unknownPublisher'),
              })}
            </p>
          </div>
          <button
            type='button'
            className='ml-inquiry-close'
            onClick={onClose}
            aria-label={t('models.detail.inquiry.close')}
            disabled={submit.isPending}
          >
            <X aria-hidden='true' />
          </button>
        </header>

        <form className='ml-inquiry-form' onSubmit={onSubmit}>
          <label className='ml-inquiry-field'>
            <span>{t('models.detail.inquiry.organization')}</span>
            <input
              type='text'
              className='ml-disc-input'
              value={organization}
              onChange={(event) => setOrganization(event.target.value)}
              placeholder={t('models.detail.inquiry.organizationPlaceholder')}
              maxLength={ORG_MAX}
              disabled={submit.isPending}
            />
          </label>
          <label className='ml-inquiry-field'>
            <span>{t('models.detail.inquiry.contact')}</span>
            <input
              type='text'
              className='ml-disc-input'
              value={contact}
              onChange={(event) => setContact(event.target.value)}
              placeholder={t('models.detail.inquiry.contactPlaceholder')}
              maxLength={CONTACT_MAX}
              disabled={submit.isPending}
              required
              aria-invalid={contactInvalid || undefined}
            />
            {contactInvalid ? (
              <span className='ml-inquiry-error' role='alert'>
                {t('models.detail.inquiry.contactInvalid')}
              </span>
            ) : null}
          </label>
          <label className='ml-inquiry-field'>
            <span>{t('models.detail.inquiry.purpose')}</span>
            <textarea
              className='ml-disc-textarea'
              value={purpose}
              onChange={(event) => setPurpose(event.target.value)}
              placeholder={t('models.detail.inquiry.purposePlaceholder')}
              rows={4}
              maxLength={PURPOSE_MAX}
              disabled={submit.isPending}
              required
            />
          </label>
          <p className='ml-inquiry-note'>{t('models.detail.inquiry.note')}</p>
          <div className='ml-inquiry-foot'>
            <button
              type='button'
              className='ml-btn ml-btn-secondary'
              onClick={onClose}
              disabled={submit.isPending}
            >
              {t('models.detail.inquiry.cancel')}
            </button>
            <button type='submit' className='ml-btn ml-btn-primary' disabled={disabled}>
              {submit.isPending ? (
                <Loader2 className='ml-spin' aria-hidden='true' />
              ) : (
                <Send aria-hidden='true' />
              )}
              {submit.isPending
                ? t('models.detail.inquiry.submitting')
                : t('models.detail.inquiry.submit')}
            </button>
          </div>
        </form>
      </div>
    </div>
  )
}