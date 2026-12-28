import { useMutation } from '@tanstack/react-query'
import { Loader2, Send } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Dialog } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { apiErrorMessage } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { ApiBusinessError, createLicenseInquiry } from '../api'
import { isValidInquiryContact } from '../labels'
import type { ModelDetail } from '../types'

const ORG_MAX = 200
const CONTACT_MAX = 200
const PURPOSE_MAX = 2000

interface LicenseInquiryDialogProps {
  detail: ModelDetail
  onClose: () => void
}

// LicenseInquiryDialog collects the details needed to store a commercial
// licence inquiry for the platform operator. It stays a plain form: the
// server stores the lead and optionally emails the operator mailbox, so no
// contact information is published on the page.
export function LicenseInquiryDialog({ detail, onClose }: LicenseInquiryDialogProps) {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.user)
  const [organization, setOrganization] = useState('')
  const [contact, setContact] = useState(() => user?.email || user?.phone || '')
  const [purpose, setPurpose] = useState('')

  const submit = useMutation({
    mutationFn: () =>
      createLicenseInquiry(detail.model, {
        publisher: detail.publisher,
        organization: organization.trim(),
        contact: contact.trim(),
        purpose: purpose.trim(),
      }),
    onSuccess: () => {
      toast.success(t('models.detail.inquiry.success'))
      onClose()
    },
    onError: (error) => {
      const message = apiErrorMessage(error)
      if (message) {
        toast.error(message)
        return
      }
      if (error instanceof ApiBusinessError) {
        if (error.code === 'INQUIRY_ALREADY_SUBMITTED') {
          toast.error(t('models.detail.inquiry.duplicate'))
          return
        }
        if (error.code === 'INVALID_CONTACT') {
          toast.error(t('models.detail.inquiry.contactInvalid'))
          return
        }
        if (error.code === 'CATALOG_CHANGED') {
          toast.error(t('models.detail.inquiry.catalogChanged'))
          return
        }
        if (error.message) {
          toast.error(error.message)
          return
        }
      }
      toast.error(t('models.detail.inquiry.failed'))
    },
  })

  const pending = submit.isPending
  const contactValue = contact.trim()
  const contactInvalid = contactValue.length > 0 && !isValidInquiryContact(contactValue)
  const disabled = !contactValue || contactInvalid || !purpose.trim() || pending

  // The shared Dialog routes Escape, backdrop clicks and the close button
  // through onClose, so guarding it here also protects a pending submission.
  const closeIfIdle = () => {
    if (!pending) onClose()
  }

  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (disabled) return
    submit.mutate()
  }

  return (
    <Dialog
      open
      onClose={closeIfIdle}
      title={t('models.detail.inquiry.title')}
      description={t('models.detail.inquiry.subtitle', {
        model: detail.display_name || detail.model,
        publisher: detail.publisher || t('models.cards.unknownPublisher'),
      })}
      closeLabel={t('models.detail.inquiry.close')}
      className='max-w-lg'
    >
      <form className='space-y-4' onSubmit={onSubmit}>
        <div className='space-y-2'>
          <Label htmlFor='license-inquiry-organization'>
            {t('models.detail.inquiry.organization')}
          </Label>
          <Input
            id='license-inquiry-organization'
            value={organization}
            onChange={(event) => setOrganization(event.target.value)}
            placeholder={t('models.detail.inquiry.organizationPlaceholder')}
            maxLength={ORG_MAX}
            disabled={pending}
          />
        </div>
        <div className='space-y-2'>
          <Label htmlFor='license-inquiry-contact'>
            {t('models.detail.inquiry.contact')}
          </Label>
          <Input
            id='license-inquiry-contact'
            value={contact}
            onChange={(event) => setContact(event.target.value)}
            placeholder={t('models.detail.inquiry.contactPlaceholder')}
            maxLength={CONTACT_MAX}
            disabled={pending}
            required
            aria-invalid={contactInvalid || undefined}
            aria-describedby={
              contactInvalid ? 'license-inquiry-contact-error' : undefined
            }
          />
          {contactInvalid ? (
            <p
              id='license-inquiry-contact-error'
              role='alert'
              className='text-sm text-destructive'
            >
              {t('models.detail.inquiry.contactInvalid')}
            </p>
          ) : null}
        </div>
        <div className='space-y-2'>
          <Label htmlFor='license-inquiry-purpose'>
            {t('models.detail.inquiry.purpose')}
          </Label>
          <textarea
            id='license-inquiry-purpose'
            className='flex min-h-[96px] w-full rounded-md border border-input bg-background px-3 py-2 text-sm shadow-sm transition-colors placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50'
            value={purpose}
            onChange={(event) => setPurpose(event.target.value)}
            placeholder={t('models.detail.inquiry.purposePlaceholder')}
            rows={4}
            maxLength={PURPOSE_MAX}
            disabled={pending}
            required
          />
        </div>
        <p className='rounded-md border border-dashed bg-muted/40 px-3 py-2 text-xs leading-relaxed text-muted-foreground'>
          {t('models.detail.inquiry.note')}
        </p>
        <div className='flex flex-wrap justify-end gap-2'>
          <Button type='button' variant='outline' onClick={closeIfIdle} disabled={pending}>
            {t('models.detail.inquiry.cancel')}
          </Button>
          <Button type='submit' disabled={disabled}>
            {pending ? (
              <Loader2 className='h-4 w-4 animate-spin' aria-hidden='true' />
            ) : (
              <Send className='h-4 w-4' aria-hidden='true' />
            )}
            {pending
              ? t('models.detail.inquiry.submitting')
              : t('models.detail.inquiry.submit')}
          </Button>
        </div>
      </form>
    </Dialog>
  )
}