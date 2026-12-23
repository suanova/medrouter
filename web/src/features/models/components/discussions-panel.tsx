import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Loader2, LogIn, MessageSquare, RotateCw, Send, Trash2 } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { apiErrorMessage } from '@/lib/api'
import { basePath } from '@/lib/base-path'
import { useAuthStore } from '@/stores/auth-store'

import {
  createDiscussion,
  createDiscussionReply,
  deleteDiscussion,
  deleteDiscussionReply,
} from '../api'
import { formatRelativeTime, initials } from '../format'
import { discussionRepliesQueryOptions, discussionsQueryOptions } from '../queries'
import type { DiscussionAuthor, DiscussionKind, DiscussionThread } from '../types'

const TITLE_MAX = 120
const BODY_MAX = 5000
const REPLY_MAX = 2000

// currentSitePath returns the router path (without BASE_PATH) so the sign-in
// redirect brings the reader back to this model page.
function currentSitePath(): string {
  const pathname = window.location.pathname
  const sitePath =
    basePath && pathname.startsWith(basePath)
      ? pathname.slice(basePath.length) || '/'
      : pathname || '/'
  return sitePath + window.location.search
}

function authorName(author: DiscussionAuthor, fallback: string): string {
  return author.display_name || author.username || fallback
}

function AuthorLine({
  author,
  createdAt,
  locale,
  fallback,
}: {
  author: DiscussionAuthor
  createdAt: string
  locale: string
  fallback: string
}) {
  const name = authorName(author, fallback)
  return (
    <div className='ml-disc-author'>
      <span className='ml-disc-avatar' aria-hidden='true'>
        {initials(name, author.username || '?')}
      </span>
      <span className='ml-disc-author-meta'>
        <strong>{name}</strong>
        <time dateTime={createdAt}>{formatRelativeTime(createdAt, locale)}</time>
      </span>
    </div>
  )
}

interface ThreadCardProps {
  kind: DiscussionKind
  targetName: string
  thread: DiscussionThread
  locale: string
}

function ThreadCard({ kind, targetName, thread, locale }: ThreadCardProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const user = useAuthStore((state) => state.user)
  const [expanded, setExpanded] = useState(false)
  const [replyText, setReplyText] = useState('')
  const unknownUser = t('models.detail.discussions.unknownUser')

  const repliesQuery = useQuery({
    ...discussionRepliesQueryOptions(kind, targetName, thread.id),
    enabled: expanded,
  })

  const refreshThreads = () =>
    queryClient.invalidateQueries({ queryKey: ['discussions', kind, targetName] })

  const replyMutation = useMutation({
    mutationFn: (body: string) => createDiscussionReply(kind, targetName, thread.id, body),
    onSuccess: () => {
      setReplyText('')
      toast.success(t('models.detail.discussions.replySent'))
      void refreshThreads()
    },
    onError: (error) => {
      toast.error(apiErrorMessage(error) ?? t('models.detail.discussions.replyFailed'))
    },
  })

  const deleteReplyMutation = useMutation({
    mutationFn: (replyId: number) => deleteDiscussionReply(kind, targetName, thread.id, replyId),
    onSuccess: () => {
      toast.success(t('models.detail.discussions.deleted'))
      void refreshThreads()
    },
    onError: (error) => {
      toast.error(apiErrorMessage(error) ?? t('models.detail.discussions.deleteFailed'))
    },
  })

  const deleteThreadMutation = useMutation({
    mutationFn: () => deleteDiscussion(kind, targetName, thread.id),
    onSuccess: () => {
      toast.success(t('models.detail.discussions.deleted'))
      void refreshThreads()
    },
    onError: (error) => {
      toast.error(apiErrorMessage(error) ?? t('models.detail.discussions.deleteFailed'))
    },
  })

  const onDeleteThread = () => {
    if (!window.confirm(t('models.detail.discussions.confirmDeleteThread'))) return
    deleteThreadMutation.mutate()
  }

  const onDeleteReply = (replyId: number) => {
    if (!window.confirm(t('models.detail.discussions.confirmDeleteReply'))) return
    deleteReplyMutation.mutate(replyId)
  }

  const onSubmitReply = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const body = replyText.trim()
    if (!body || replyMutation.isPending) return
    replyMutation.mutate(body)
  }

  const replies = repliesQuery.data?.replies ?? []
  const toggleLabel = expanded
    ? t('models.detail.discussions.collapse')
    : thread.reply_count > 0
      ? t('models.detail.discussions.repliesCount', { count: thread.reply_count })
      : t('models.detail.discussions.reply')

  return (
    <article className='ml-disc-thread'>
      <div className='ml-disc-thread-head'>
        <AuthorLine
          author={thread.author}
          createdAt={thread.created_at}
          locale={locale}
          fallback={unknownUser}
        />
        {thread.can_delete ? (
          <button
            type='button'
            className='ml-disc-delete'
            onClick={onDeleteThread}
            disabled={deleteThreadMutation.isPending}
          >
            <Trash2 aria-hidden='true' />
            <span>{t('models.detail.discussions.deleteThread')}</span>
          </button>
        ) : null}
      </div>

      <h3 className='ml-disc-thread-title'>{thread.title}</h3>
      <p className='ml-disc-body'>{thread.body}</p>

      <div className='ml-disc-thread-foot'>
        <button
          type='button'
          className='ml-disc-toggle'
          aria-expanded={expanded}
          aria-controls={`ml-disc-replies-${thread.id}`}
          onClick={() => setExpanded((value) => !value)}
        >
          <MessageSquare aria-hidden='true' />
          {toggleLabel}
        </button>
      </div>

      {expanded ? (
        <div className='ml-disc-replies' id={`ml-disc-replies-${thread.id}`}>
          {repliesQuery.isPending ? (
            <p className='ml-disc-note'>
              <Loader2 className='ml-spin' aria-hidden='true' />
              {t('models.detail.discussions.loadingReplies')}
            </p>
          ) : null}

          {repliesQuery.isError ? (
            <p className='ml-disc-note'>
              {t('models.detail.discussions.repliesFailed')}{' '}
              <button
                type='button'
                className='ml-disc-link'
                onClick={() => void repliesQuery.refetch()}
              >
                {t('models.detail.discussions.retry')}
              </button>
            </p>
          ) : null}

          {repliesQuery.isSuccess && replies.length === 0 ? (
            <p className='ml-disc-note'>{t('models.detail.discussions.noReplies')}</p>
          ) : null}

          {replies.length > 0 ? (
            <div className='ml-disc-reply-list'>
              {replies.map((reply) => (
                <div className='ml-disc-reply' key={reply.id}>
                  <div className='ml-disc-reply-head'>
                    <AuthorLine
                      author={reply.author}
                      createdAt={reply.created_at}
                      locale={locale}
                      fallback={unknownUser}
                    />
                    {reply.can_delete ? (
                      <button
                        type='button'
                        className='ml-disc-delete'
                        onClick={() => onDeleteReply(reply.id)}
                        disabled={deleteReplyMutation.isPending}
                      >
                        <Trash2 aria-hidden='true' />
                        <span>{t('models.detail.discussions.deleteReply')}</span>
                      </button>
                    ) : null}
                  </div>
                  <p className='ml-disc-body'>{reply.body}</p>
                </div>
              ))}
            </div>
          ) : null}

          {user ? (
            <form className='ml-disc-reply-form' onSubmit={onSubmitReply}>
              <textarea
                className='ml-disc-textarea ml-disc-textarea-sm'
                value={replyText}
                onChange={(event) => setReplyText(event.target.value)}
                placeholder={t('models.detail.discussions.replyPlaceholder')}
                aria-label={t('models.detail.discussions.replyPlaceholder')}
                rows={2}
                maxLength={REPLY_MAX}
                disabled={replyMutation.isPending}
              />
              <button
                type='submit'
                className='ml-btn ml-btn-primary ml-btn-sm'
                disabled={!replyText.trim() || replyMutation.isPending}
              >
                {replyMutation.isPending ? (
                  <Loader2 className='ml-spin' aria-hidden='true' />
                ) : (
                  <Send aria-hidden='true' />
                )}
                {replyMutation.isPending
                  ? t('models.detail.discussions.sending')
                  : t('models.detail.discussions.send')}
              </button>
            </form>
          ) : (
            <p className='ml-disc-note'>
              {t('models.detail.discussions.signInReply')}{' '}
              <Link
                to='/sign-in'
                search={{ redirect: currentSitePath() }}
                className='ml-disc-link'
              >
                {t('models.detail.discussions.signIn')}
              </Link>
            </p>
          )}
        </div>
      ) : null}
    </article>
  )
}

interface DiscussionsPanelProps {
  kind: DiscussionKind
  name: string
  /** Tab id prefix used by the host detail page: ml for models, ds for datasets. */
  tabPrefix?: string
}

export function DiscussionsPanel({ kind, name, tabPrefix = 'ml' }: DiscussionsPanelProps) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const user = useAuthStore((state) => state.user)
  const initialized = useAuthStore((state) => state.initialized)
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')

  const discussionsQuery = useQuery(discussionsQueryOptions(kind, name))

  const createMutation = useMutation({
    mutationFn: () => createDiscussion(kind, name, { title: title.trim(), body: body.trim() }),
    onSuccess: () => {
      setTitle('')
      setBody('')
      toast.success(t('models.detail.discussions.published'))
      void queryClient.invalidateQueries({
        queryKey: ['discussions', kind, name],
      })
    },
    onError: (error) => {
      toast.error(apiErrorMessage(error) ?? t('models.detail.discussions.publishFailed'))
    },
  })

  const onSubmitThread = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!title.trim() || !body.trim() || createMutation.isPending) return
    createMutation.mutate()
  }

  const total = discussionsQuery.data?.total ?? 0
  const threads = discussionsQuery.data?.threads ?? []

  return (
    <section
      className='ml-panel'
      role='tabpanel'
      id={`${tabPrefix}-panel-discussions`}
      aria-labelledby={`${tabPrefix}-tab-discussions`}
    >
      <div className='ml-panel-head'>
        <h2>{t('models.detail.discussions.title')}</h2>
        {discussionsQuery.isSuccess ? (
          <span className='ml-meta'>
            {total === 1
              ? t('models.detail.discussions.metaOne')
              : t('models.detail.discussions.meta', { count: total })}
          </span>
        ) : null}
      </div>

      {initialized && user ? (
        <form className='ml-disc-composer' onSubmit={onSubmitThread}>
          <h3 className='ml-disc-composer-title'>{t('models.detail.discussions.composerTitle')}</h3>
          <input
            type='text'
            className='ml-disc-input'
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            placeholder={t('models.detail.discussions.titlePlaceholder')}
            aria-label={t('models.detail.discussions.titlePlaceholder')}
            maxLength={TITLE_MAX}
            disabled={createMutation.isPending}
          />
          <textarea
            className='ml-disc-textarea'
            value={body}
            onChange={(event) => setBody(event.target.value)}
            placeholder={t('models.detail.discussions.bodyPlaceholder')}
            aria-label={t('models.detail.discussions.bodyPlaceholder')}
            rows={4}
            maxLength={BODY_MAX}
            disabled={createMutation.isPending}
          />
          <div className='ml-disc-composer-foot'>
            <span className='ml-disc-hint'>{t('models.detail.discussions.asUser', {
              name: user.display_name || user.username,
            })}</span>
            <button
              type='submit'
              className='ml-btn ml-btn-primary'
              disabled={!title.trim() || !body.trim() || createMutation.isPending}
            >
              {createMutation.isPending ? (
                <Loader2 className='ml-spin' aria-hidden='true' />
              ) : (
                <Send aria-hidden='true' />
              )}
              {createMutation.isPending
                ? t('models.detail.discussions.publishing')
                : t('models.detail.discussions.publish')}
            </button>
          </div>
        </form>
      ) : null}

      {initialized && !user ? (
        <div className='ml-disc-signin'>
          <LogIn aria-hidden='true' />
          <p>{t('models.detail.discussions.signInPrompt')}</p>
          <Link
            to='/sign-in'
            search={{ redirect: currentSitePath() }}
            className='ml-btn ml-btn-primary ml-btn-sm'
          >
            {t('models.detail.discussions.signIn')}
          </Link>
        </div>
      ) : null}

      {discussionsQuery.isPending ? (
        <div className='ml-disc-list' aria-busy='true'>
          {[0, 1].map((index) => (
            <div className='ml-disc-thread' key={index}>
              <span className='ml-skeleton' style={{ width: 132, height: 12 }} />
              <span className='ml-skeleton' style={{ width: '52%', height: 16, marginTop: 16 }} />
              <span className='ml-skeleton' style={{ width: '100%', height: 12, marginTop: 14 }} />
              <span className='ml-skeleton' style={{ width: '78%', height: 12, marginTop: 10 }} />
            </div>
          ))}
        </div>
      ) : null}

      {discussionsQuery.isError ? (
        <div className='ml-empty'>
          <strong>{t('models.detail.discussions.loadFailed')}</strong>
          <button
            type='button'
            className='ml-btn ml-btn-secondary'
            onClick={() => void discussionsQuery.refetch()}
          >
            <RotateCw aria-hidden='true' />
            {t('models.detail.discussions.retry')}
          </button>
        </div>
      ) : null}

      {discussionsQuery.isSuccess && threads.length === 0 ? (
        <div className='ml-empty ml-disc-empty'>
          <strong>{t('models.detail.discussions.emptyTitle')}</strong>
          <span>{t('models.detail.discussions.emptyText')}</span>
        </div>
      ) : null}

      {threads.length > 0 ? (
        <div className='ml-disc-list'>
          {threads.map((thread) => (
            <ThreadCard
              key={thread.id}
              kind={kind}
              targetName={name}
              thread={thread}
              locale={locale}
            />
          ))}
        </div>
      ) : null}
    </section>
  )
}