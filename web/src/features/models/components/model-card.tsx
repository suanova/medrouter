import { Link } from '@tanstack/react-router'
import { Cpu, Layers, Play } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { StarButton } from '@/features/favorites/star-button'

import { formatRelativeTime, initials } from '../format'
import { modelDescription } from '../labels'
import type { ModelSummary } from '../types'
import { InlineMarkdown } from './inline-markdown'

interface ModelCardProps {
  model: ModelSummary
  mine?: boolean
}

function isGated(boundary: string): boolean {
  return /申请|gated|restricted|research only|仅研究|需申请/i.test(boundary)
}

export function ModelCard({ model, mine }: ModelCardProps) {
  const { t, i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const mark =
    model.publisher_initials || initials(model.publisher, model.display_name)

  return (
    <div className='ml-model-card-wrap'>
      <Link
        to='/models/$name'
        params={{ name: model.model }}
        search={mine ? { mine: true } : undefined}
        className='ml-model-card'
      >
        <div className='ml-model-top'>
          <span className='ml-org-mark' aria-hidden='true'>
            {mark}
          </span>
          <div className='ml-model-id'>
            <span className='ml-model-org'>
              {model.publisher || t('models.cards.unknownPublisher')}
            </span>
            <span className='ml-model-name' title={model.display_name}>
              {model.display_name}
            </span>
          </div>
          {model.runnable ? (
            <span
              className='ml-runnable-badge'
              title={t('models.cards.runnableHint')}
            >
              <Play aria-hidden='true' />
              {t('models.cards.runnable')}
            </span>
          ) : null}
          {model.task ? (
            <span className='ml-task-chip'>{model.task}</span>
          ) : null}
        </div>

        <p className='ml-model-desc'>
          <InlineMarkdown text={modelDescription(model, t)} />
        </p>

        <div className='ml-model-tags'>
          {model.evidence ? (
            <span className='ml-evidence-tag' data-level={model.evidence}>
              {model.evidence}
            </span>
          ) : null}
          {model.usage_boundary ? (
            <span
              className={
                isGated(model.usage_boundary)
                  ? 'ml-usage-badge is-gated'
                  : 'ml-usage-badge'
              }
              title={model.usage_boundary}
            >
              <span className='ml-usage-text'>{model.usage_boundary}</span>
            </span>
          ) : null}
          {model.tags.slice(0, 2).map((tag) => (
            <span className='ml-tag' key={tag}>
              {tag}
            </span>
          ))}
        </div>

        <div className='ml-model-foot'>
          <span
            className='ml-metric'
            title={t('models.cards.versions', { count: model.version_count })}
          >
            <Layers aria-hidden='true' />
            {model.version_count}
          </span>
          <span
            className='ml-metric'
            title={t('models.cards.runtimes', {
              count: model.compatible_profile_count,
            })}
          >
            <Cpu aria-hidden='true' />
            {model.compatible_profile_count}
          </span>
          <span className='ml-updated'>
            {t('models.cards.updated', {
              time: formatRelativeTime(model.updated_at, locale),
            })}
          </span>
        </div>
      </Link>
      <StarButton kind='model' name={model.model} variant='icon' />
    </div>
  )
}
