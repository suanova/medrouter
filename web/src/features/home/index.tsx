import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { SiteHeader } from '@/components/site-header'
import { datasetListQueryOptions } from '@/features/datasets/queries'
import { modelListQueryOptions } from '@/features/models/queries'

import { DatasetStrip } from './dataset-strip'
import { FeaturedModels } from './featured-models'
import { Hero } from './hero'
import { SceneGrid } from './scene-grid'
import './home.css'

export function HomePage() {
  const { t } = useTranslation()
  const modelsQuery = useQuery(modelListQueryOptions)
  const datasetsQuery = useQuery(datasetListQueryOptions)
  const models = modelsQuery.data?.models ?? []
  const datasets = datasetsQuery.data?.datasets ?? []

  return (
    <div className='hm-scope'>
      <SiteHeader />
      <main className='hm-main'>
        <Hero />
        <div className='hm-container hm-stack'>
          <SceneGrid models={models} />
          <FeaturedModels
            models={models}
            loading={modelsQuery.isPending}
            error={modelsQuery.isError}
            onRetry={() => void modelsQuery.refetch()}
          />
          <DatasetStrip datasets={datasets} loading={datasetsQuery.isPending} />
          <section className='hm-note'>
            <p className='hm-note-title'>{t('home.note.title')}</p>
            <p className='hm-note-body'>{t('home.note.body')}</p>
          </section>
        </div>
      </main>

      <footer className='hm-footer'>
        <div className='hm-container hm-footer-inner'>
          <span className='hm-footer-copy'>© 2026 MedRouter</span>
          <nav className='hm-footer-links' aria-label={t('home.footer.linksLabel')}>
            <Link to='/models'>{t('home.footer.links.modelCatalog')}</Link>
            <span aria-hidden='true'>/</span>
            <Link to='/datasets'>{t('home.footer.links.datasetCatalog')}</Link>
            <span aria-hidden='true'>/</span>
            <Link to='/privacy-policy'>{t('home.footer.links.privacy')}</Link>
            <span aria-hidden='true'>/</span>
            <Link to='/user-agreement'>{t('home.footer.links.terms')}</Link>
          </nav>
        </div>
      </footer>
    </div>
  )
}
