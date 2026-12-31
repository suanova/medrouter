import {
  ArrowUp,
  ChevronDown,
  FolderPlus,
  Loader2,
  Paperclip,
  Plus,
  Square,
  Wrench,
  X,
} from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { apiErrorMessage } from '@/lib/api'

import { uploadAttachment } from '../api'
import type {
  ChatAttachment,
  ChatModel,
  ChatUploadSettings,
} from '../types'

interface PendingAttachment {
  id: string
  name: string
  state: 'uploading' | 'ready' | 'error'
  attachment?: ChatAttachment
  error?: string
}

interface UploadCandidate {
  file: File
  relativePath?: string
}

interface ChatComposerProps {
  disabled: boolean
  sending: boolean
  canceling: boolean
  running: boolean
  uploads: ChatUploadSettings | null
  preset: string
  presetLocked: boolean
  onPresetChange: (preset: string) => void
  showPreset?: boolean
  allowFolderUpload?: boolean
  apiBase?: string
  /** The selected conversation id, used to scope attachment drafts. */
  conversationId?: string
  /** Uploads are stored under uploads/<userId>/<sessionId>/ */
  sessionId?: string
  /** Create an empty conversation when uploading before one exists. */
  ensureSessionId?: () => string
  placeholder?: string
  models: ChatModel[]
  model: string
  onModelChange: (model: string) => void
  maxPromptChars: number
  onSend: (prompt: string, attachments: ChatAttachment[]) => Promise<string | null>
  onCancel: () => void
}

const PRESETS = ['standard', 'ptc', 'chat'] as const

/**
 * Floating composer modelled on the dsh Web UI: one rounded card with the
 * message box on top and a tool row underneath (+ attach, preset, model, send).
 */
export function ChatComposer({
  disabled,
  sending,
  canceling,
  running,
  uploads,
  preset,
  presetLocked,
  onPresetChange,
  showPreset = true,
  allowFolderUpload = false,
  apiBase = '/chat',
  conversationId,
  sessionId = '',
  ensureSessionId,
  placeholder,
  models,
  model,
  onModelChange,
  maxPromptChars,
  onSend,
  onCancel,
}: ChatComposerProps) {
  const { t } = useTranslation()
  const [prompt, setPrompt] = useState('')
  const [pending, setPending] = useState<PendingAttachment[]>([])
  const pendingRef = useRef<PendingAttachment[]>([])
  const updatePending = useCallback(
    (updater: (current: PendingAttachment[]) => PendingAttachment[]) => {
      pendingRef.current = updater(pendingRef.current)
      setPending(pendingRef.current)
    },
    []
  )
  const [error, setError] = useState('')
  const conversationIdRef = useRef(conversationId ?? '')
  const fileInput = useRef<HTMLInputElement | null>(null)
  const folderInput = useRef<HTMLInputElement | null>(null)
  const textarea = useRef<HTMLTextAreaElement | null>(null)

  const uploading = pending.some((item) => item.state === 'uploading')
  const readyAttachments = pending
    .filter((item) => item.state === 'ready' && item.attachment)
    .map((item) => item.attachment as ChatAttachment)
  const overLimit = prompt.length > maxPromptChars
  const canSend =
    !disabled && !sending && !uploading && prompt.trim().length > 0 && !overLimit

  // Attachment drafts belong to one conversation. A switch clears the draft;
  // the one exception is the initial upload that caused ensureSessionId to
  // create the very first conversation.
  useEffect(() => {
    const previous = conversationIdRef.current
    const next = conversationId ?? ''
    if (previous !== next) {
      if (!(previous === '' && next !== '')) {
        pendingRef.current = []
        setPending([])
        setError('')
      }
      conversationIdRef.current = next
    }
  }, [conversationId])

  // Grow with the message up to a limit, then scroll.
  useEffect(() => {
    const node = textarea.current
    if (!node) {
      return
    }
    node.style.height = 'auto'
    node.style.height = `${Math.min(node.scrollHeight, 168)}px`
  }, [prompt])

  const addFiles = async (candidates: UploadCandidate[]) => {
    if (!uploads?.enabled) {
      return
    }
    setError('')
    const room = Math.max(0, uploads.max_files - pendingRef.current.length)
    if (candidates.length > room) {
      setError(t('chat.tooManyFiles', { count: uploads.max_files }))
    }
    const batch: Array<{ id: string; name: string; file: File; relativePath?: string }> = []
    for (const candidate of candidates) {
      const { file, relativePath } = candidate
      const name = relativePath || file.name
      if (file.size > uploads.max_bytes) {
        setError(t('chat.fileTooLarge', { mb: Math.floor(uploads.max_bytes / (1 << 20)) }))
        continue
      }
      if (batch.length >= room) {
        break
      }
      batch.push({
        id: `${name}-${file.size}-${Math.random().toString(36).slice(2, 8)}`,
        name,
        file,
        relativePath,
      })
    }
    if (batch.length === 0) {
      return
    }
    // Reserve every slot before the first await so another picker event cannot
    // enqueue more attachments than the backend accepts.
    updatePending((current) => [
      ...current,
      ...batch.map((item) => ({ id: item.id, name: item.name, state: 'uploading' as const })),
    ])
    const uploadConversationId = conversationIdRef.current
    const uploadSessionId = sessionId || ensureSessionId?.() || undefined
    const updateUpload = (updater: (current: PendingAttachment[]) => PendingAttachment[]) => {
      // Ignore completions after the user moved to another conversation.
      if (
        uploadConversationId !== '' &&
        conversationIdRef.current !== uploadConversationId
      ) {
        return
      }
      updatePending(updater)
    }
    for (const item of batch) {
      try {
        const attachment = await uploadAttachment(
          item.file,
          apiBase,
          item.relativePath,
          uploadSessionId
        )
        updateUpload((current) =>
          current.map((entry) =>
            entry.id === item.id ? { ...entry, state: 'ready', attachment } : entry
          )
        )
      } catch (uploadError) {
        const message = apiErrorMessage(uploadError) ?? t('chat.uploadFailed')
        updateUpload((current) =>
          current.map((entry) =>
            entry.id === item.id ? { ...entry, state: 'error', error: message } : entry
          )
        )
      }
    }
  }

  const submit = async () => {
    if (!canSend) {
      return
    }
    setError('')
    const message = prompt.trim()
    const attachments = readyAttachments
    // Clear the draft as soon as the turn is submitted: sendPrompt appends the
    // user message to the conversation synchronously, so keeping the text made
    // a slow or failed submit look like an unsent message.
    setPrompt('')
    updatePending(() => [])
    try {
      const failure = await onSend(message, attachments)
      if (failure) {
        setError(failure)
      }
    } catch (error) {
      setError(apiErrorMessage(error) ?? 'Could not start the turn')
    }
  }

  return (
    <div className='chat-composer'>
      <div className='chat-composer-box'>
        {pending.length > 0 ? (
          <ul className='chat-pending'>
            {pending.map((item) => (
              <li key={item.id} className={`chat-pending-item is-${item.state}`}>
                <Paperclip aria-hidden='true' />
                <span>{item.name}</span>
                {item.state === 'uploading' ? (
                  <Loader2 aria-hidden='true' className='chat-spinner' />
                ) : null}
                {item.state === 'error' ? <em>{item.error}</em> : null}
                <button
                  type='button'
                  onClick={() =>
                    updatePending((current) => current.filter((entry) => entry.id !== item.id))
                  }
                  aria-label={t('chat.removeAttachment', { name: item.name })}
                >
                  <X aria-hidden='true' />
                </button>
              </li>
            ))}
          </ul>
        ) : null}

        <textarea
          ref={textarea}
          className='chat-textarea'
          rows={1}
          value={prompt}
          placeholder={
            disabled ? t('chat.disabledPlaceholder') : (placeholder ?? t('chat.placeholder'))
          }
          disabled={disabled}
          onChange={(event) => setPrompt(event.target.value)}
          onKeyDown={(event) => {
            // Enter sends, Shift+Enter breaks the line, and an IME composition
            // (Chinese/Japanese input) never sends: Enter there commits the
            // candidate, not the message.
            if (event.key !== 'Enter' || event.shiftKey) {
              return
            }
            if (event.nativeEvent.isComposing || event.keyCode === 229) {
              return
            }
            event.preventDefault()
            void submit()
          }}
        />

        <div className='chat-composer-row'>
          <div className='chat-composer-left'>
            <button
              type='button'
              className='chat-round-btn'
              onClick={() => fileInput.current?.click()}
              disabled={
                disabled || !uploads?.enabled || pending.length >= (uploads?.max_files ?? 0)
              }
              title={uploads?.enabled ? t('chat.attach') : t('chat.uploadsDisabled')}
              aria-label={t('chat.attach')}
            >
              <Plus aria-hidden='true' />
            </button>
            <input
              ref={fileInput}
              type='file'
              multiple
              hidden
              accept={uploads?.accept.join(',')}
              onChange={(event) => {
                if (event.target.files) {
                  void addFiles(Array.from(event.target.files).map((file) => ({ file })))
                }
                event.target.value = ''
              }}
            />
            {allowFolderUpload ? (
              <>
                <button
                  type='button'
                  className='chat-round-btn'
                  onClick={() => folderInput.current?.click()}
                  disabled={
                    disabled || !uploads?.enabled || pending.length >= (uploads?.max_files ?? 0)
                  }
                  title={uploads?.enabled ? t('chat.attachFolder') : t('chat.uploadsDisabled')}
                  aria-label={t('chat.attachFolder')}
                >
                  <FolderPlus aria-hidden='true' />
                </button>
                <input
                  ref={(node) => {
                    folderInput.current = node
                    if (node) {
                      node.setAttribute('webkitdirectory', '')
                      node.setAttribute('directory', '')
                    }
                  }}
                  type='file'
                  multiple
                  hidden
                  onChange={(event) => {
                    if (event.target.files) {
                      const files = Array.from(event.target.files).map((file) => ({
                        file,
                        relativePath: file.webkitRelativePath || file.name,
                      }))
                      void addFiles(files)
                    }
                    event.target.value = ''
                  }}
                />
              </>
            ) : null}
            {showPreset ? (
              <label
                className={`chat-pill${presetLocked ? ' is-locked' : ''}`}
                title={presetLocked ? t('chat.presetLocked') : t('chat.preset')}
              >
                <Wrench aria-hidden='true' />
                <select
                  value={PRESETS.includes(preset as (typeof PRESETS)[number]) ? preset : 'standard'}
                  onChange={(event) => onPresetChange(event.target.value)}
                  disabled={disabled || running || presetLocked}
                  aria-label={t('chat.preset')}
                >
                  {PRESETS.map((value) => (
                    <option key={value} value={value}>
                      {t(`chat.presets.${value}`)}
                    </option>
                  ))}
                </select>
                <ChevronDown aria-hidden='true' />
              </label>
            ) : null}
          </div>

          <div className='chat-composer-right'>
            <label className='chat-model' title={t('chat.model')}>
              <select
                value={model || models[0]?.id || ''}
                onChange={(event) => onModelChange(event.target.value)}
                disabled={disabled || models.length === 0}
                aria-label={t('chat.model')}
              >
                {models.map((option) => (
                  <option key={option.id} value={option.id} title={option.id}>
                    {option.name || option.id}
                  </option>
                ))}
              </select>
              <ChevronDown aria-hidden='true' />
            </label>
            {running ? (
              <button
                type='button'
                className='chat-send-btn is-stop'
                onClick={onCancel}
                disabled={canceling}
                aria-label={t('chat.stop')}
                title={t('chat.stop')}
              >
                {canceling ? (
                  <Loader2 aria-hidden='true' className='chat-spinner' />
                ) : (
                  <Square aria-hidden='true' />
                )}
              </button>
            ) : (
              <button
                type='button'
                className='chat-send-btn'
                onClick={() => void submit()}
                disabled={!canSend}
                aria-label={t('chat.send')}
                title={t('chat.send')}
              >
                {sending ? (
                  <Loader2 aria-hidden='true' className='chat-spinner' />
                ) : (
                  <ArrowUp aria-hidden='true' />
                )}
              </button>
            )}
          </div>
        </div>

        {overLimit ? (
          <p className='chat-composer-error' role='alert'>
            {t('chat.promptTooLong', { max: maxPromptChars })}
          </p>
        ) : error ? (
          <p className='chat-composer-error' role='alert'>
            {error}
          </p>
        ) : null}
      </div>
    </div>
  )
}
