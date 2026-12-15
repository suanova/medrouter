import { ArrowUpRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { withBasePath } from '@/lib/base-path'

import type { AssistantLink, AssistantMessage } from './types'

function linkLabel(link: AssistantLink, chinese: boolean): string {
  return chinese ? link.label_zh : link.label_en
}

/**
 * Link chips are plain anchors on purpose.
 *
 * Paths come from the server's curated knowledge base and can carry a query
 * string ("/models?department=影像"); the typed router takes `to` and `search`
 * separately, so turning them into <Link> would need brittle casts for no real
 * gain. A normal navigation also reuses the base-path helper the rest of the
 * site uses.
 */
function LinkChips({ links }: { links: AssistantLink[] }) {
  const { i18n } = useTranslation()
  const chinese = i18n.language.startsWith('zh')
  if (links.length === 0) return null

  return (
    <div className='asst-links'>
      {links.map((link) => (
        <a key={link.path} className='asst-link' href={withBasePath(link.path)}>
          <span>{linkLabel(link, chinese)}</span>
          <ArrowUpRight className='asst-link-icon' aria-hidden='true' />
        </a>
      ))}
    </div>
  )
}

export function AssistantBubble({ message }: { message: AssistantMessage }) {
  const { t } = useTranslation()

  if (message.role === 'user') {
    return (
      <div className='asst-row asst-row-user'>
        <p className='asst-bubble asst-bubble-user'>{message.content}</p>
      </div>
    )
  }

  if (message.role === 'notice') {
    return (
      <div className='asst-row'>
        <p className='asst-bubble asst-bubble-notice'>
          {message.content || t('assistant.unavailable')}
        </p>
      </div>
    )
  }

  return (
    <div className='asst-row'>
      <div className='asst-bubble asst-bubble-assistant'>
        {message.pending ? (
          <span className='asst-typing' aria-label={t('assistant.thinking')}>
            <i />
            <i />
            <i />
          </span>
        ) : (
          <>
            {message.refusal ? <p className='asst-scope'>{t('assistant.outOfScope')}</p> : null}
            <p className='asst-answer'>{message.content}</p>
            <LinkChips links={message.links ?? []} />
          </>
        )}
      </div>
    </div>
  )
}