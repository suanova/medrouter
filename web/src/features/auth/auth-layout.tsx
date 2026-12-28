import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { BrandLogo } from '@/components/brand-logo'
import { LanguageToggle } from '@/components/language-toggle'
import { ThemeToggle } from '@/components/theme-toggle'

import './auth-layout.css'

export function AuthLayout({ children }: { children: React.ReactNode }) {
  const { t } = useTranslation()
  const steps = [t('auth.panel.step1'), t('auth.panel.step2'), t('auth.panel.step3')]

  return (
    <div className='auth-page'>
      <header className='auth-header'>
        <div className='auth-header-inner'>
          <Link to='/' className='site-brand'>
            <span className='site-brand-mark' aria-hidden='true'>
              <BrandLogo showWordmark={false} />
            </span>
            <span className='site-brand-name'>MedRouter</span>
          </Link>
          <div className='auth-header-actions'>
            <ThemeToggle />
            <LanguageToggle />
          </div>
        </div>
      </header>

      <main className='auth-main'>
        <div className='auth-grid'>
          <aside className='auth-aside'>
            <p className='auth-aside-kicker'>{t('auth.panel.kicker')}</p>
            <h2 className='auth-aside-title'>
              <span>{t('auth.panel.titleLine1')}</span>
              <span>{t('auth.panel.titleLine2')}</span>
            </h2>
            <p className='auth-aside-sub'>{t('auth.panel.subtitle')}</p>
            <ol className='auth-steps'>
              {steps.map((step, index) => (
                <li key={step}>
                  <span>{String(index + 1).padStart(2, '0')}</span>
                  {step}
                </li>
              ))}
            </ol>
          </aside>

          <div className='auth-card'>{children}</div>
        </div>
      </main>

      <footer className='auth-footer'>
        <div className='auth-footer-inner'>
          <span className='auth-footer-copy'>© 2026 MedRouter</span>
          <nav className='auth-footer-links' aria-label={t('home.footer.linksLabel')}>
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
