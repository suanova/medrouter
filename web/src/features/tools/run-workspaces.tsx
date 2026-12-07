import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Workspace } from '../studio/workspaces-api'

import { RunPanel } from './run-panel'

/**
 * List of running special-purpose models and the form for the selected one.
 * Shared by the Chat run tab; Studio links here instead of duplicating it.
 */
export function RunWorkspaces({
  workspaces,
  initialName,
}: {
  workspaces: Workspace[]
  initialName?: string
}) {
  const { t } = useTranslation()
  const [picked, setPicked] = useState<string | null>(null)
  const runnable = workspaces.filter(
    (workspace) =>
      workspace.kind === 'inference' && workspace.phase === 'running' && workspace.invoke_kind
  )
  const selected = runnable.find((workspace) => workspace.name === (picked ?? initialName)) ?? runnable[0]

  if (runnable.length === 0) {
    return (
      <div className='st-empty'>
        <strong>{t('studio.run.emptyTitle')}</strong>
        <span>{t('studio.run.emptyText')}</span>
      </div>
    )
  }

  return (
    <section className='st-run' aria-label={t('studio.run.title')}>
      <div className='st-run-body'>
        <div className='st-run-list'>
          {runnable.map((workspace) => (
            <button
              key={workspace.id}
              type='button'
              className={selected?.id === workspace.id ? 'st-run-item is-active' : 'st-run-item'}
              onClick={() => setPicked(workspace.name)}
            >
              <strong>{workspace.matched.model_version || workspace.name}</strong>
              <span>{t(`studio.run.kinds.${workspace.invoke_kind}`)}</span>
            </button>
          ))}
        </div>
        {selected ? <RunPanel key={selected.id} workspace={selected} /> : null}
      </div>
    </section>
  )
}
