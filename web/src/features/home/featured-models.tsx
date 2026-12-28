import { Link } from '@tanstack/react-router'
import { ArrowUpRight, RotateCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { modelDescription } from '@/features/models/labels'
import type { ModelSummary } from '@/features/models/types'

import { SectionHead } from './section-head'
import { pickFeaturedModels } from './select'

interface FeaturedModelsProps {
  models: ModelSummary[]
  loading: boolean
  error: boolean
  onRetry: () => void
}

function modelUseLine(model: ModelSummary): string {
  return [model.task || model.department || model.modality, model.quantization]
    .filter(Boolean)
    .join(' · ')
}

export function FeaturedModels({ models, loading, error, onRetry }: FeaturedModelsProps) {
  const { t } = useTranslation()
  const featured = pickFeaturedModels(models, 3)

  if (!loading && !error && featured.length === 0) return null

  return (
    <section className='hm-section' id='models'>
      <SectionHead
        kicker={t('home.models.kicker')}
        title={t('home.models.title')}
        action={
          <Link to='/models' className='hm-view-all'>
            {t('home.models.viewAll')}
            <span aria-hidden='true'>→</span>
          </Link>
        }
      />

      {error ? (
        <div className='hm-error'>
          <p>{t('home.models.empty')}</p>
          <button type='button' className='hm-btn hm-btn-secondary' onClick={onRetry}>
            <RotateCw aria-hidden='true' />
            {t('home.models.retry')}
          </button>
        </div>
      ) : null}

      {loading ? (
        <div className='hm-model-grid' aria-hidden='true'>
          {[0, 1, 2].map((index) => (
            <div className='hm-model-card hm-card-skeleton' key={index}>
              <div className='hm-skeleton hm-skeleton-badges' />
              <div className='hm-skeleton hm-skeleton-title' />
              <div className='hm-skeleton hm-skeleton-line' />
              <div className='hm-skeleton hm-skeleton-line short' />
            </div>
          ))}
        </div>
      ) : null}

      {!loading && !error ? (
        <div className='hm-model-grid'>
          {featured.map((model) => {
            const useLine = modelUseLine(model)
            return (
              <Link
                key={model.model}
                to='/models/$name'
                params={{ name: model.model }}
                className='hm-model-card'
              >
                <div className='hm-card-top'>
                  <div className='hm-badges'>
                    {model.evidence ? (
                      <span
                        className='hm-badge hm-badge-evidence'
                        data-level={model.evidence}
                      >
                        {model.evidence}
                      </span>
                    ) : null}
                    {model.runnable ? (
                      <span className='hm-badge hm-badge-ok'>
                        {t('models.cards.runnable')}
                      </span>
                    ) : null}
                  </div>
                  <ArrowUpRight aria-hidden='true' className='hm-card-arrow' />
                </div>
                <h3 className='hm-model-name'>{model.display_name}</h3>
                {useLine ? <p className='hm-model-use'>{useLine}</p> : null}
                <p className='hm-model-desc'>{modelDescription(model, t)}</p>
                <p className='hm-model-meta'>
                  {`${model.publisher || t('models.cards.unknownPublisher')} · ${t(
                    'models.cards.versions',
                    { count: model.version_count }
                  )}`}
                </p>
              </Link>
            )
          })}
        </div>
      ) : null}
    </section>
  )
}
