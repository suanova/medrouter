import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import routeConnector from './assets/route-connector.svg'

const ROUTE_CHIPS = ['chip1', 'chip2', 'chip3'] as const

const ROUTE_CANDIDATES = [
  {
    name: 'home.hero.preview.samples.imaging.candidate1Name',
    meta: 'home.hero.preview.samples.imaging.candidate1Meta',
  },
  {
    name: 'home.hero.preview.samples.imaging.candidate2Name',
    meta: 'home.hero.preview.samples.imaging.candidate2Meta',
  },
  {
    name: 'home.hero.preview.samples.imaging.candidate3Name',
    meta: 'home.hero.preview.samples.imaging.candidate3Meta',
  },
] as const

export function Hero() {
  const { t } = useTranslation()

  return (
    <section className='hm-hero'>
      <div className='hm-hero-copy'>
        <p className='hm-kicker'>{t('home.hero.kicker')}</p>
        <h1 className='hm-title'>
          <span>{t('home.hero.titlePrefix')}</span>
          <span>{t('home.hero.titleMark')}</span>
        </h1>
        <p className='hm-hero-subtitle'>{t('home.hero.subtitle')}</p>
        <div className='hm-hero-actions'>
          <Link to='/models' className='hm-btn hm-btn-primary'>
            {t('home.hero.primaryAction')}
            <span aria-hidden='true'>→</span>
          </Link>
          <Link to='/sign-up' className='hm-btn hm-btn-secondary'>
            {t('home.hero.secondaryAction')}
          </Link>
        </div>
      </div>

      <aside
        className='hm-route'
        aria-label={t('home.hero.preview.label')}
      >
        <p className='hm-route-kicker'>{t('home.hero.preview.routeKicker')}</p>
        <h2 className='hm-route-title'>{t('home.hero.preview.routeTitle')}</h2>

        <div className='hm-route-chips'>
          {ROUTE_CHIPS.map((key) => (
            <span key={key}>{t(`home.hero.preview.${key}`)}</span>
          ))}
        </div>

        <div className='hm-route-map'>
          <img
            src={routeConnector}
            alt=''
            aria-hidden='true'
            className='hm-route-connector'
            width={57}
            height={119}
          />
          <ol className='hm-route-candidates'>
            {ROUTE_CANDIDATES.map((candidate, index) => (
              <li
                key={candidate.name}
                className={index === 0 ? 'is-selected' : undefined}
              >
                <span className='hm-route-name'>{t(candidate.name)}</span>
                <span className='hm-route-meta'>{t(candidate.meta)}</span>
              </li>
            ))}
          </ol>
        </div>

        <p className='hm-route-note'>{t('home.hero.preview.footnote')}</p>
      </aside>
    </section>
  )
}
