import { useQuery } from '@tanstack/react-query'
import { AlertTriangle, Database, Loader2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SiteHeader } from '@/components/site-header'
import { ChatComposer } from '@/features/chat/components/chat-composer'
import { ChatThread } from '@/features/chat/components/chat-thread'
import { ConversationList } from '@/features/chat/components/conversation-list'
import { useChatConversations } from '@/features/chat/hooks/use-chat-conversations'
import { useChatPolling, useChatTask } from '@/features/chat/hooks/use-chat-task'
import { fetchChatStatus } from '@/features/chat/api'
import { newChatId } from '@/features/chat/lib/conversations'
import type { ChatAttachment } from '@/features/chat/types'
import { apiErrorMessage } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

const API_BASE = '/science'

/**
 * Science workbench. It deliberately shares the turn/task UI with Chat but
 * talks to /api/science (the isolated dsh-science runtime and its own data
 * volume), so research workbooks never touch Chat sessions or uploads.
 */
export function SciencePage() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.user)

  const statusQuery = useQuery({
    queryKey: ['science', 'status'],
    queryFn: () => fetchChatStatus(API_BASE),
    staleTime: 60_000,
  })
  const status = statusQuery.data
  const defaultPreset = status?.default_preset || 'science'
  const models = status?.models ?? []
  const defaultModel = status?.default_model || models[0]?.id || ''
  const hasModels = models.length > 0

  const {
    conversations,
    activeConversation,
    activeId,
    selectConversation,
    createConversation,
    updateConversation,
    removeConversation,
  } = useChatConversations(user?.id ?? null, defaultPreset, defaultModel, 'science')
  const { sendPrompt, cancel, sending, canceling } = useChatTask(updateConversation, API_BASE)
  useChatPolling(activeConversation, updateConversation, API_BASE)
  const [actionError, setActionError] = useState('')

  useEffect(() => {
    if (!activeConversation || !defaultModel) {
      return
    }
    const current = activeConversation.model
    const stillRunning = models.some((option) => option.id === current)
    if (current && stillRunning) {
      return
    }
    updateConversation(activeConversation.id, (conversation) => ({
      ...conversation,
      model: defaultModel,
    }))
  }, [activeConversation, defaultModel, models, updateConversation])

  const enabled = Boolean(status?.enabled)
  const running = Boolean(
    activeConversation?.turns.some((turn) => turn.state === 'running')
  )

  const handleCreate = useCallback(() => {
    if (activeConversation && activeConversation.turns.length === 0) {
      return
    }
    createConversation({
      preset: defaultPreset,
      model: activeConversation?.model || defaultModel,
    })
  }, [activeConversation, createConversation, defaultModel, defaultPreset])

  const ensureConversation = useCallback(() => {
    if (activeConversation) {
      if (activeConversation.sessionId) {
        return activeConversation
      }
      const sessionId = newChatId('api')
      updateConversation(activeConversation.id, (conversation) => ({
        ...conversation,
        sessionId,
        sessionFresh: true,
      }))
      return { ...activeConversation, sessionId, sessionFresh: true }
    }
    return createConversation({
      preset: defaultPreset,
      model: activeConversation?.model || defaultModel,
    })
  }, [
    activeConversation,
    createConversation,
    defaultModel,
    defaultPreset,
    updateConversation,
  ])

  const handleSend = useCallback(
    async (prompt: string, attachments: ChatAttachment[]): Promise<string | null> => {
      if (running) {
        return null
      }
      setActionError('')
      const conversation = ensureConversation()
      return sendPrompt(conversation, prompt, attachments)
    },
    [ensureConversation, running, sendPrompt]
  )

  const handleModelChange = useCallback(
    (model: string) => {
      if (!activeConversation) {
        createConversation({ preset: defaultPreset, model })
        return
      }
      updateConversation(activeConversation.id, (conversation) => ({ ...conversation, model }))
    },
    [activeConversation, createConversation, defaultPreset, updateConversation]
  )

  const handleCancel = useCallback(async () => {
    if (!activeConversation) {
      return
    }
    setActionError('')
    const error = await cancel(activeConversation)
    if (error) {
      setActionError(error)
    }
  }, [activeConversation, cancel])

  return (
    <div className='ml-scope'>
      <SiteHeader />
      <main className='ml-main'>
        <div className='ml-container chat-container'>
          <header className='chat-page-head'>
            <div>
              <p className='chat-kicker'>DSH · dsh-medicine</p>
              <h1>{t('science.title')}</h1>
              <p className='chat-lead'>{t('science.lead')}</p>
            </div>
            <span className='chat-local-note'>{t('science.localHistory')}</span>
          </header>

          <div className='science-data-note' role='note'>
            <Database aria-hidden='true' />
            <span>
              {t('science.dataNote', {
                mb: Math.floor((status?.uploads?.max_bytes ?? 104857600) / (1 << 20)),
                files: status?.uploads?.max_files ?? 10,
              })}
            </span>
          </div>

          {statusQuery.isError ? (
            <div className='chat-banner is-error' role='alert'>
              <AlertTriangle aria-hidden='true' />
              {apiErrorMessage(statusQuery.error) ?? t('chat.statusFailed')}
            </div>
          ) : null}
          {statusQuery.isPending ? (
            <div className='chat-banner'>
              <Loader2 aria-hidden='true' className='chat-spinner' />
              {t('chat.loading')}
            </div>
          ) : null}
          {status && !enabled ? (
            <div className='chat-banner is-warning' role='status'>
              <AlertTriangle aria-hidden='true' />
              {t('science.disabledText')}
            </div>
          ) : null}
          {status && enabled && !hasModels ? (
            <div className='chat-banner is-warning' role='status'>
              <AlertTriangle aria-hidden='true' />
              {t('science.noModelsText')}
            </div>
          ) : null}
          {actionError ? (
            <div className='chat-banner is-error' role='alert'>
              <AlertTriangle aria-hidden='true' />
              {actionError}
            </div>
          ) : null}

          <div className='chat-shell'>
            <ConversationList
              conversations={conversations}
              activeId={activeId}
              onSelect={selectConversation}
              onCreate={handleCreate}
              onDelete={removeConversation}
            />
            <section className='chat-panel' aria-label={t('science.title')}>
              <div className='chat-panel-head'>
                <div>
                  <h2>{activeConversation?.title || t('science.untitled')}</h2>
                  <p>{t('science.panelNote')}</p>
                </div>
                {running ? <span className='chat-live'>{t('chat.running')}</span> : null}
              </div>
              <ChatThread
                conversation={activeConversation}
                enabled={enabled}
                apiBase={API_BASE}
                artifactScope='science'
                emptyTitle={t('science.emptyTitle')}
                emptyText={t('science.emptyText')}
              />
              <ChatComposer
                disabled={!enabled || statusQuery.isPending || !hasModels || running}
                sending={sending}
                canceling={canceling}
                running={running}
                uploads={status?.uploads ?? null}
                preset={defaultPreset}
                presetLocked
                showPreset={false}
                allowFolderUpload
                apiBase={API_BASE}
                conversationId={activeConversation?.id}
                sessionId={activeConversation?.sessionId ?? ''}
                ensureSessionId={() => ensureConversation().sessionId}
                placeholder={t('science.placeholder')}
                onPresetChange={() => undefined}
                models={models}
                model={activeConversation?.model || defaultModel}
                onModelChange={handleModelChange}
                maxPromptChars={status?.max_prompt_chars ?? 100000}
                onSend={handleSend}
                onCancel={() => {
                  void handleCancel()
                }}
              />
            </section>
          </div>
        </div>
      </main>
    </div>
  )
}