import { useQuery } from '@tanstack/react-query'
import { MessageCircle, Sparkles, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { fetchAssistantStatus } from './api'
import { AssistantPanel } from './assistant-panel'
import './assistant.css'

/**
 * The floating entry point for the help widget.
 *
 * It renders nothing until /assistant/status says the feature is configured,
 * so a deployment without an assistant keeps a clean page instead of showing
 * a button that cannot answer.
 */
export function AssistantLauncher() {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  const { data } = useQuery({
    queryKey: ['assistant-status'],
    queryFn: fetchAssistantStatus,
    staleTime: 5 * 60 * 1000,
    retry: false,
  })

  useEffect(() => {
    if (!open) return
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [open])

  if (!data?.enabled) return null

  return (
    <>
      {open ? (
        <AssistantPanel suggestions={data.suggestions ?? []} onClose={() => setOpen(false)} />
      ) : null}
      <button
        type='button'
        className={`asst-launcher${open ? ' is-open' : ''}`}
        onClick={() => setOpen((current) => !current)}
        aria-expanded={open}
        aria-label={open ? t('assistant.close') : t('assistant.open')}
        title={t('assistant.title')}
      >
        {open ? <X className='h-5 w-5' /> : <MessageCircle className='h-5 w-5' />}
        {open ? null : (
          <span className='asst-launcher-badge' aria-hidden='true'>
            <Sparkles className='h-2.5 w-2.5' />
            AI
          </span>
        )}
        {open ? null : <span className='asst-launcher-label'>{t('assistant.open')}</span>}
      </button>
    </>
  )
}