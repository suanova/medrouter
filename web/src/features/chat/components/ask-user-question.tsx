import { CheckCircle2, MessageCircleQuestion, Send } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { apiErrorMessage } from '@/lib/api'

import { answerQuestion } from '../api'
import type { ChatPendingQuestion, ChatQuestion, ChatQuestionAnswer } from '../types'

interface AskUserQuestionProps {
  taskId: string
  batch: ChatPendingQuestion
  apiBase?: string
}

/**
 * Renders a running DSH ask_user_question call and submits the selected
 * options/custom text back through the task API, so the waiting tool call can
 * continue without falling through the timeout skip.
 */
export function AskUserQuestion({ taskId, batch, apiBase = '/chat' }: AskUserQuestionProps) {
  const { t } = useTranslation()
  const idBase = useId()
  const [selected, setSelected] = useState<Record<string, string[]>>({})
  const [custom, setCustom] = useState<Record<string, string>>({})
  const [submitting, setSubmitting] = useState(false)
  const [submitted, setSubmitted] = useState(false)
  const [error, setError] = useState('')

  const toggleOption = (question: ChatQuestion, label: string) => {
    setError('')
    setSelected((current) => {
      const picked = current[question.id] ?? []
      if (!question.multiSelect) {
        return { ...current, [question.id]: [label] }
      }
      return {
        ...current,
        [question.id]: picked.includes(label)
          ? picked.filter((item) => item !== label)
          : [...picked, label],
      }
    })
    if (!question.multiSelect) {
      setCustom((current) => ({ ...current, [question.id]: '' }))
    }
  }

  const changeCustom = (question: ChatQuestion, value: string) => {
    setError('')
    setCustom((current) => ({ ...current, [question.id]: value }))
    if (!question.multiSelect && value.trim().length > 0) {
      setSelected((current) => ({ ...current, [question.id]: [] }))
    }
  }

  const submit = async () => {
    const answers: ChatQuestionAnswer[] = batch.questions.map((question) => {
      const text = (custom[question.id] ?? '').trim()
      const picked = selected[question.id] ?? []
      const labels = question.multiSelect ? picked : text ? [] : picked
      return {
        id: question.id,
        selected: labels,
        ...(text ? { custom: text } : {}),
      }
    })
    const missing = answers.some((answer) => answer.selected.length === 0 && !answer.custom)
    if (missing) {
      setError(t('chat.questionRequired'))
      return
    }
    setSubmitting(true)
    setError('')
    try {
      await answerQuestion(taskId, batch.callId, answers, apiBase)
      setSubmitted(true)
    } catch (submitError) {
      setError(apiErrorMessage(submitError) ?? t('chat.questionSubmitFailed'))
    } finally {
      setSubmitting(false)
    }
  }

  if (submitted) {
    return (
      <div className='chat-question is-submitted' role='status'>
        <CheckCircle2 aria-hidden='true' />
        <span>{t('chat.questionSubmitted')}</span>
      </div>
    )
  }

  return (
    <section className='chat-question' aria-label={t('chat.questionTitle')}>
      <div className='chat-question-head'>
        <MessageCircleQuestion aria-hidden='true' />
        <strong>{t('chat.questionTitle')}</strong>
      </div>
      {batch.questions.map((question, index) => {
        const picked = selected[question.id] ?? []
        const questionDomId = `${idBase}-question-${index}`
        const optionName = `${questionDomId}-options`
        return (
          <div key={question.id} className='chat-question-item'>
            {question.header ? (
              <p className='chat-question-kicker'>{question.header}</p>
            ) : null}
            <p id={questionDomId} className='chat-question-text'>{question.question}</p>
            {question.detail ? (
              <p className='chat-question-detail'>{question.detail}</p>
            ) : null}
            {question.options && question.options.length > 0 ? (
              <div
                className='chat-question-options'
                role={question.multiSelect ? 'group' : 'radiogroup'}
                aria-labelledby={questionDomId}
              >
                {question.options.map((option) => {
                  const active = picked.includes(option.label)
                  return (
                    <label
                      key={option.label}
                      className={`chat-question-option${active ? ' is-selected' : ''}`}
                    >
                      <input
                        type={question.multiSelect ? 'checkbox' : 'radio'}
                        name={optionName}
                        value={option.label}
                        checked={active}
                        onChange={() => toggleOption(question, option.label)}
                      />
                      <span className='chat-question-option-copy'>
                        <span className='chat-question-option-label'>{option.label}</span>
                        {option.description ? (
                          <span className='chat-question-option-desc'>{option.description}</span>
                        ) : null}
                      </span>
                    </label>
                  )
                })}
              </div>
            ) : null}
            {question.multiSelect ? (
              <p className='chat-question-hint'>{t('chat.questionMultiHint')}</p>
            ) : null}
            <input
              type='text'
              className='chat-question-custom'
              value={custom[question.id] ?? ''}
              onChange={(event) => changeCustom(question, event.target.value)}
              placeholder={
                question.options && question.options.length > 0
                  ? t('chat.questionOther')
                  : t('chat.questionAnswer')
              }
              aria-labelledby={questionDomId}
            />
          </div>
        )
      })}
      {error ? (
        <p className='chat-question-error' role='alert'>
          {error}
        </p>
      ) : null}
      <div className='chat-question-actions'>
        <button
          type='button'
          className='chat-question-submit'
          onClick={() => void submit()}
          disabled={submitting}
        >
          <Send aria-hidden='true' />
          {submitting ? t('chat.questionSubmitting') : t('chat.questionSubmit')}
        </button>
      </div>
    </section>
  )
}
