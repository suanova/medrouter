import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import type { ModelSummary } from '@/features/models/types'

import { HOME_SCENES } from './scenes'
import { SectionHead } from './section-head'
import { bestEvidence, modelsForScene } from './select'

interface SceneGridProps {
  models: ModelSummary[]
}

export function SceneGrid({ models }: SceneGridProps) {
  const { t } = useTranslation()

  return (
    <section className='hm-section' id='scenes'>
      <SectionHead
        kicker={t('home.scenes.kicker')}
        title={t('home.scenes.title')}
      />
      <div className='hm-scenes'>
        {HOME_SCENES.map((scene, index) => {
          const matches = modelsForScene(models, scene.filters)
          const evidence = bestEvidence(matches)
          return (
            <Link
              key={scene.id}
              to='/models'
              search={scene.filters}
              className='hm-scene-card'
            >
              <span className='hm-scene-index'>
                {`${String(index + 1).padStart(2, '0')}  /`}
              </span>
              <h3 className='hm-scene-title'>
                {t(`home.scenes.items.${scene.id}.title`)}
              </h3>
              <p className='hm-scene-desc'>
                {t(`home.scenes.items.${scene.id}.description`)}
              </p>
              <p className='hm-scene-meta'>
                {models.length > 0 ? (
                  <>
                    <span>{t('home.scenes.models', { n: matches.length })}</span>
                    {evidence ? (
                      <span>
                        {` · ${t('home.scenes.bestEvidence', { level: evidence })}`}
                      </span>
                    ) : null}
                  </>
                ) : (
                  <span>{t('home.scenes.enter')}</span>
                )}
                <span className='hm-arrow' aria-hidden='true'>
                  →
                </span>
              </p>
            </Link>
          )
        })}
      </div>
    </section>
  )
}
