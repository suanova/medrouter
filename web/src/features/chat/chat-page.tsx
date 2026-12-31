import { useQuery } from '@tanstack/react-query'
import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { AlertTriangle, Loader2 } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { SiteHeader } from '@/components/site-header'
import { WORKSPACES_QUERY_KEY, fetchWorkspaces } from '@/features/studio/workspaces-api'
import { RunWorkspaces } from '@/features/tools/run-workspaces'
import { apiErrorMessage } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { fetchChatStatus } from './api'
import { newChatId } from './lib/conversations'
import { ChatComposer } from './components/chat-composer'
import { ChatThread } from './components/chat-thread'
import { ConversationList } from './components/conversation-list'
import { useChatConversations } from './hooks/use-chat-conversations'
import { useChatPolling, useChatTask } from './hooks/use-chat-task'
import { needsRunTabRedirect, preferredTab } from './search'
import type { ChatAttachment } from './types'

export function ChatPage() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.user)

  const statusQuery = useQuery({
    queryKey: ['chat', 'status'],
    queryFn: () => fetchChatStatus(),
    staleTime: 60_000,
  })
  const workspacesQuery = useQuery({
    queryKey: WORKSPACES_QUERY_KEY,
    queryFn: fetchWorkspaces,
    enabled: Boolean(user),
  })
  const status = statusQuery.data
  const defaultPreset = status?.default_preset || 'standard'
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
  } = useChatConversations(user?.id ?? null, defaultPreset, defaultModel)
  const { sendPrompt, cancel, sending, canceling } = useChatTask(updateConversation)
  useChatPolling(activeConversation, updateConversation)

  const search = useSearch({ from: '/_authenticated/chat' })
  const navigate = useNavigate()
  // Deployments that only expose a native task cannot be driven from the chat
  // composer, so their links belong on the run tab even without ?tab=run.
  const nativeModels = useMemo(
    () =>
      new Set(
        (workspacesQuery.data ?? [])
          .filter((workspace) => workspace.invoke_kind)
          .map((workspace) => workspace.name)
      ),
    [workspacesQuery.data]
  )
  const redirectToRunTab = needsRunTabRedirect(search, nativeModels)
  const tab = preferredTab(search, nativeModels)
  const launched = useRef('')
  const refetched = useRef('')

  // Make the address bar agree with the tab that was chosen, so the URL can be
  // copied and shared and still land on the same place. Only fill in a missing
  // tab: an explicit tab selection always wins.
  useEffect(() => {
    if (!redirectToRunTab) {
      return
    }
    void navigate({
      to: '/chat',
      search: { ...search, tab: 'run' },
      replace: true,
    })
  }, [navigate, redirectToRunTab, search])

  // The Studio Open button lands here with model=<inference service> and a
  // unique nonce. Create a fresh conversation once the model list confirms the
  // deployment is running, then clear the query so a reload does not repeat it.
  useEffect(() => {
    const requestedModel = search.model
    const nonce = search.new
    if (!requestedModel || !nonce) {
      return
    }
    if (nativeModels.has(requestedModel)) {
      // Nothing to converse with: drop the nonce and stay on the run tab
      // instead of retrying the model list forever.
      if (launched.current !== `${requestedModel}:${nonce}`) {
        launched.current = `${requestedModel}:${nonce}`
        void navigate({
          to: '/chat',
          search: { tab: 'run', model: requestedModel },
          replace: true,
        })
      }
      return
    }
    if (!status) {
      return
    }
    const key = `${requestedModel}:${nonce}`
    if (!models.some((option) => option.id === requestedModel)) {
      // A deployment may have just started; ask the catalog once for a fresh
      // model list instead of silently opening the default conversation.
      if (refetched.current !== key) {
        refetched.current = key
        void statusQuery.refetch()
      }
      return
    }
    if (launched.current === key) {
      return
    }
    launched.current = key
    createConversation({ model: requestedModel })
    // Only the one-shot nonce is spent; an explicit tab survives the reload.
    void navigate({ to: '/chat', search: search.tab ? { tab: search.tab } : {}, replace: true })
  }, [
    createConversation,
    models,
    nativeModels,
    navigate,
    search.model,
    search.new,
    search.tab,
    status,
    statusQuery,
  ])

  const enabled = Boolean(status?.enabled)
  const running = Boolean(
    activeConversation?.turns.some((turn) => turn.state === 'running')
  )

  // Keep the conversation's model usable: adopt the default when none is set
  // (records written before the picker existed) and move off a deployment that
  // is no longer running.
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

  const handleCreate = useCallback(() => {
    // Do not stack empty conversations: pressing "new" on a blank one is a
    // no-op.
    if (activeConversation && activeConversation.turns.length === 0) {
      return
    }
    createConversation({ model: activeConversation?.model || defaultModel })
  }, [activeConversation, createConversation, defaultModel])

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
    return createConversation({ model: defaultModel })
  }, [activeConversation, createConversation, defaultModel, updateConversation])

  const handleSend = useCallback(
    async (prompt: string, attachments: ChatAttachment[]): Promise<string | null> => {
      const conversation = ensureConversation()
      return sendPrompt(conversation, prompt, attachments)
    },
    [ensureConversation, sendPrompt]
  )

  const handlePresetChange = useCallback(
    (preset: string) => {
      if (!activeConversation) {
        createConversation({ preset, model: defaultModel })
        return
      }
      updateConversation(activeConversation.id, (conversation) => ({ ...conversation, preset }))
    },
    [activeConversation, createConversation, defaultModel, updateConversation]
  )

  const handleModelChange = useCallback(
    (model: string) => {
      if (!activeConversation) {
        createConversation({ model })
        return
      }
      updateConversation(activeConversation.id, (conversation) => ({ ...conversation, model }))
    },
    [activeConversation, createConversation, updateConversation]
  )

  const handleCancel = useCallback(() => {
    if (activeConversation) {
      void cancel(activeConversation)
    }
  }, [activeConversation, cancel])

  const selectTab = (next: 'chat' | 'run') => {
    void navigate({ to: '/chat', search: { ...search, tab: next } })
  }

  return (
    <div className='ml-scope'>
      <SiteHeader />
      <main className='ml-main'>
        <div className='ml-container chat-container'>
          <header className='chat-page-head'>
            <div>
              <p className='chat-kicker'>
                {tab === 'chat' ? 'DSH · DeepSeek Harness' : t('chat.runKicker')}
              </p>
              <h1>{tab === 'chat' ? t('chat.title') : t('chat.runTitle')}</h1>
              <p className='chat-lead'>{tab === 'chat' ? t('chat.lead') : t('chat.runLead')}</p>
            </div>
            {tab === 'chat' ? (
              <span className='chat-local-note'>{t('chat.localHistory')}</span>
            ) : null}
          </header>

          <div className='chat-tabs' role='tablist' aria-label={t('chat.title')}>
            <button
              type='button'
              role='tab'
              aria-selected={tab === 'chat'}
              className={tab === 'chat' ? 'chat-tab is-active' : 'chat-tab'}
              onClick={() => selectTab('chat')}
            >
              {t('chat.tabs.chat')}
            </button>
            <button
              type='button'
              role='tab'
              aria-selected={tab === 'run'}
              className={tab === 'run' ? 'chat-tab is-active' : 'chat-tab'}
              onClick={() => selectTab('run')}
            >
              {t('chat.tabs.run')}
            </button>
          </div>

          {tab === 'run' ? (
            <RunWorkspaces
              key={search.model ?? 'run'}
              workspaces={workspacesQuery.data ?? []}
              initialName={search.model}
            />
          ) : (
            <>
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
                  {t('chat.disabledText')}
                </div>
              ) : null}
              {status && enabled && !hasModels ? (
                <div className='chat-banner is-warning' role='status'>
                  <AlertTriangle aria-hidden='true' />
                  <span>
                    {t('chat.noModelsText')}{' '}
                    <Link to='/studio' className='chat-banner-link'>
                      {t('chat.goStudio')}
                    </Link>
                  </span>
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
                <section className='chat-panel' aria-label={t('chat.title')}>
                  <div className='chat-panel-head'>
                    <div>
                      <h2>{activeConversation?.title || t('chat.untitled')}</h2>
                      <p>{t('chat.panelNote')}</p>
                    </div>
                    {running ? <span className='chat-live'>{t('chat.running')}</span> : null}
                  </div>
                  <ChatThread conversation={activeConversation} enabled={enabled} />
                  <ChatComposer
                    disabled={!enabled || statusQuery.isPending || !hasModels}
                    sending={sending}
                    canceling={canceling}
                    running={running}
                    uploads={status?.uploads ?? null}
                    preset={activeConversation?.preset ?? defaultPreset}
                    presetLocked={Boolean(activeConversation && activeConversation.turns.length > 0)}
                    onPresetChange={handlePresetChange}
                    models={models}
                    model={activeConversation?.model || defaultModel}
                    onModelChange={handleModelChange}
                    maxPromptChars={status?.max_prompt_chars ?? 100000}
                    conversationId={activeConversation?.id}
                    sessionId={activeConversation?.sessionId ?? ''}
                    ensureSessionId={() => ensureConversation().sessionId}
                    onSend={handleSend}
                    onCancel={handleCancel}
                  />
                </section>
              </div>
            </>
          )}
        </div>
      </main>
    </div>
  )
}
