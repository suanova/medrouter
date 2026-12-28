import { Link } from '@tanstack/react-router'
import { ChevronDown } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useAuthStore } from '@/stores/auth-store'

import type { Lang } from './harvey-data'

function userInitials(name: string): string {
  const parts = name.trim().split(/[\s._-]+/).filter(Boolean)
  const letters =
    parts.length > 1 ? [parts[0][0], parts[1][0]] : [name.trim()[0]]
  return letters.join('').toUpperCase() || 'U'
}

interface HarveyNavProps {
  darkTriggerId: string
}

export function HarveyNav({ darkTriggerId }: HarveyNavProps) {
  const { i18n } = useTranslation()
  const lang: Lang = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const user = useAuthStore((state) => state.user)
  const initialized = useAuthStore((state) => state.initialized)
  const [scrolled, setScrolled] = useState(false)
  const [darkHeader, setDarkHeader] = useState(false)

  useEffect(() => {
    const onScroll = () => {
      setScrolled(window.scrollY > 12)
      const darkEl = document.getElementById(darkTriggerId)
      if (darkEl) {
        const rect = darkEl.getBoundingClientRect()
        setDarkHeader(rect.top <= 72)
      }
    }
    onScroll()
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [darkTriggerId])

  const toggleLanguage = () => {
    void i18n.changeLanguage(lang === 'zh' ? 'en' : 'zh')
  }

  return (
    <header
      className='hv-header'
      data-theme={darkHeader ? 'black' : 'white'}
      data-scrolled={scrolled ? 'true' : 'false'}
    >
      <div className='hv-nav-container hv-nav-inner'>
        <div className='hv-nav-left'>
          <Link to='/' className='hv-wordmark'>
            MedRouter
          </Link>

          <nav
            className='hv-nav-links'
            aria-label={lang === 'zh' ? '主导航' : 'Main navigation'}
          >
            <Link to='/models' className='hv-nav-link'>
              {lang === 'zh' ? '模型' : 'Models'}
              <ChevronDown size={13} strokeWidth={1.8} aria-hidden='true' />
            </Link>
            <Link to='/datasets' className='hv-nav-link'>
              {lang === 'zh' ? '数据集' : 'Datasets'}
            </Link>
            <Link to='/studio' className='hv-nav-link'>
              {lang === 'zh' ? '算力' : 'Compute'}
            </Link>
            <a href='#solutions' className='hv-nav-link'>
              {lang === 'zh' ? '解决方案' : 'Solutions'}
              <ChevronDown size={13} strokeWidth={1.8} aria-hidden='true' />
            </a>
            <a href='#research' className='hv-nav-link'>
              {lang === 'zh' ? '研究' : 'Research'}
              <ChevronDown size={13} strokeWidth={1.8} aria-hidden='true' />
            </a>
            <Link to='/about' className='hv-nav-link'>
              {lang === 'zh' ? '公司' : 'Company'}
            </Link>
          </nav>
        </div>

        <div className='hv-nav-actions'>
          <button
            type='button'
            className='hv-lang-btn'
            onClick={toggleLanguage}
            aria-label={lang === 'zh' ? 'Switch to English' : '切换为中文'}
          >
            {lang === 'zh' ? 'EN' : '中文'}
          </button>

          {!initialized ? null : user ? (
            <Link
              to='/dashboard'
              className='hv-avatar'
              title={lang === 'zh' ? '控制台' : 'Dashboard'}
              aria-label={lang === 'zh' ? '控制台' : 'Dashboard'}
            >
              {userInitials(user.display_name || user.username)}
            </Link>
          ) : (
            <>
              <Link
                to='/sign-in'
                className={`hv-btn hv-btn-sm ${
                  darkHeader ? 'hv-btn-outline-light' : 'hv-btn-outline-dark'
                }`}
              >
                {lang === 'zh' ? '登录' : 'Sign in'}
              </Link>
              <Link
                to='/studio'
                className={`hv-btn hv-btn-sm ${
                  darkHeader ? 'hv-btn-solid-light' : 'hv-btn-solid-dark'
                }`}
              >
                {lang === 'zh' ? '进入控制台' : 'Console'}
              </Link>
            </>
          )}
        </div>
      </div>
    </header>
  )
}
