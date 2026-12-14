import { ArrowUp, Sparkles, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { AssistantBubble } from './assistant-message'
import type { AssistantSuggestion } from './types'
import { useAssistant } from './use-assistant'

interface AssistantPanelProps {
  suggestions: AssistantSuggestion[]
  onClose: () => void
}

export function AssistantPanel({ suggestions, onClose }: AssistantPanelProps) {
  const { t, i18n } = useTranslation()
  const chinese = i18n.language.startsWith('zh')
  const { messages, pending, ask, retry } = useAssistant()
  const [draft, setDraft] = useState('')
  const scrollRef = useRef<HTMLDivElement | null>(null)
  const inputRef = useRef<HTMLTextAreaElement | null>(null)

  useEffect(() => {
    inputRef.current?.focus()
  }, [])

  useEffect(() => {
    const container = scrollRef.current
    if (container) container.scrollTop = container.scrollHeight
  }, [messages])

  const submit = () => {
    const question = draft.trim()
    if (!question || pending) return
    setDraft('')
    void ask({ question })
  }

  const label = (suggestion: AssistantSuggestion) =>
    chinese ? suggestion.question_zh : suggestion.question_en

  // The first screen offers the built-in questions; afterwards each answer
  // carries its own follow-ups, so the chips stay in context.
  const initialSuggestions = messages.length === 0 ? suggestions : []

  return (
    <section
      className='asst-panel'
      role='dialog'
      aria-modal='false'
      aria-label={t('assistant.title')}
    >
      <header className='asst-head'>
        <span className='asst-head-mark' aria-hidden='true'>
          <Sparkles className='h-4 w-4' />
        </span>
        <div className='asst-head-text'>
          <p className='asst-head-title'>{t('assistant.title')}</p>
          <p className='asst-head-sub'>{t('assistant.subtitle')}</p>
        </div>
        <button type='button' className='asst-icon-btn' onClick={onClose} aria-label={t('assistant.close')}>
          <X className='h-4 w-4' />
        </button>
      </header>

      <div className='asst-body' ref={scrollRef}>
        {messages.length === 0 ? (
          <div className='asst-row'>
            <div className='asst-bubble asst-bubble-assistant'>
              <p className='asst-answer'>{t('assistant.greeting')}</p>
            </div>
          </div>
        ) : null}

        {messages.map((message) => (
          <div key={message.id}>
            <AssistantBubble message={message} />
            {message.role === 'assistant' && !message.pending && (message.suggestions?.length ?? 0) > 0 ? (
              <div className='asst-followups'>
                {(message.suggestions ?? []).slice(0, 3).map((suggestion) => (
                  <button
                    key={suggestion.topic_id}
                    type='button'
                    className='asst-chip asst-chip-small'
                    disabled={pending}
                    onClick={() => retry(suggestion)}
                  >
                    {label(suggestion)}
                  </button>
                ))}
              </div>
            ) : null}
          </div>
        ))}

        {initialSuggestions.length > 0 ? (
          <div className='asst-suggestions' aria-label={t('assistant.suggested')}>
            {initialSuggestions.map((suggestion) => (
              <button
                key={suggestion.topic_id}
                type='button'
                className='asst-chip'
                disabled={pending}
                onClick={() => retry(suggestion)}
              >
                {label(suggestion)}
              </button>
            ))}
          </div>
        ) : null}
      </div>

      <form
        className='asst-composer'
        onSubmit={(event) => {
          event.preventDefault()
          submit()
        }}
      >
        <textarea
          ref={inputRef}
          className='asst-input'
          rows={1}
          value={draft}
          placeholder={t('assistant.placeholder')}
          onChange={(event) => setDraft(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter' && !event.shiftKey) {
              event.preventDefault()
              submit()
            }
          }}
        />
        <button
          type='submit'
          className='asst-send'
          disabled={pending || draft.trim() === ''}
          aria-label={t('assistant.send')}
        >
          <ArrowUp className='h-4 w-4' />
        </button>
      </form>
      <p className='asst-foot'>{t('assistant.scope')}</p>
    </section>
  )
}