import { useSearch } from '@tanstack/react-router'
import { Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { SiteHeader } from '@/components/site-header'

import { UploadCreatePanel } from './upload-create-panel'

export function UploadPage() {
  const { t } = useTranslation()
  const search = useSearch({ from: '/_authenticated/upload' })

  return (
    <div className='min-h-svh bg-background'>
      <SiteHeader />
      <main className='mx-auto w-full max-w-5xl px-6 pb-24 pt-14 sm:pt-16'>
        <div className='flex items-center gap-2 text-xs uppercase tracking-widest text-muted-foreground'>
          <Upload aria-hidden='true' className='h-4 w-4' />
          {t('uploads.eyebrow')}
        </div>
        <h1 className='mt-3 text-3xl font-semibold tracking-tight sm:text-4xl'>
          {t('uploads.title')}
        </h1>
        <p className='mt-3 max-w-2xl text-sm text-muted-foreground'>
          {t('uploads.subtitle')}
        </p>

        <div className='mt-8'>
          <UploadCreatePanel
            key={`${search.kind ?? ''}-${search.visibility ?? ''}-${search.name ?? ''}`}
            initialKind={search.kind}
            initialVisibility={search.visibility}
            initialName={search.name}
            showMine
          />
        </div>
      </main>
    </div>
  )
}
