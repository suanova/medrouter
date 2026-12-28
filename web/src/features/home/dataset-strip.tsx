import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import type { DatasetSummary } from '@/features/datasets/types'
import { formatNumber } from '@/features/models/format'

import { SectionHead } from './section-head'
import { datasetAccess, pickFeaturedDatasets } from './select'

interface DatasetStripProps {
  datasets: DatasetSummary[]
  loading: boolean
}

export function DatasetStrip({ datasets, loading }: DatasetStripProps) {
  const { t, i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const featured = pickFeaturedDatasets(datasets, 3)

  if (!loading && featured.length === 0) return null

  return (
    <section className='hm-section' id='datasets'>
      <SectionHead
        kicker={t('home.datasets.kicker')}
        title={t('home.datasets.title')}
        action={
          <Link to='/datasets' className='hm-view-all'>
            {t('home.datasets.viewAll')}
            <span aria-hidden='true'>→</span>
          </Link>
        }
      />

      {loading ? (
        <div className='hm-dataset-grid' aria-hidden='true'>
          {[0, 1, 2].map((index) => (
            <div className='hm-dataset-card hm-card-skeleton' key={index}>
              <div className='hm-skeleton hm-skeleton-title' />
              <div className='hm-skeleton hm-skeleton-line' />
            </div>
          ))}
        </div>
      ) : (
        <div className='hm-dataset-grid'>
          {featured.map((dataset) => {
            const meta = [
              dataset.format,
              dataset.record_count !== undefined && dataset.record_count !== null
                ? t('home.datasets.records', {
                    n: formatNumber(dataset.record_count, locale),
                  })
                : undefined,
              t(`home.datasets.access.${datasetAccess(dataset.access)}`),
            ]
              .filter(Boolean)
              .join(' · ')
            return (
              <Link
                key={dataset.dataset}
                to='/datasets/$name'
                params={{ name: dataset.dataset }}
                className='hm-dataset-card'
              >
                <h3 className='hm-dataset-name'>{dataset.display_name}</h3>
                <p className='hm-dataset-meta'>{meta}</p>
              </Link>
            )
          })}
        </div>
      )}
    </section>
  )
}
