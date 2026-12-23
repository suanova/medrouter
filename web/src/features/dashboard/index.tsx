import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import {
  ArrowRight,
  Boxes,
  CheckCircle2,
  Circle,
  Database,
  LogOut,
  MessageSquare,
  ScrollText,
  Server,
  Star,
  Upload,
  Workflow,
} from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { SiteHeader } from '@/components/site-header'
import { Button, buttonVariants } from '@/components/ui/button'
import { logoutRequest } from '@/features/auth/api'
import { fetchChatStatus } from '@/features/chat/api'
import { datasetListQueryOptions } from '@/features/datasets/queries'
import type { Favorite } from '@/features/favorites/api'
import { favoritesQueryOptions } from '@/features/favorites/star-button'
import { formatDate, formatRelativeTime } from '@/features/models/format'
import { modelListQueryOptions } from '@/features/models/queries'
import {
  fetchWorkspaces,
  WORKSPACES_QUERY_KEY,
  type Workspace,
} from '@/features/studio/workspaces-api'
import { selfQueryOptions } from '@/lib/auth-query'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

type QuickTarget = '/models' | '/studio' | '/chat'

function SectionCard({
  title,
  action,
  children,
}: {
  title: string
  action?: ReactNode
  children: ReactNode
}) {
  return (
    <section className='rounded-2xl border bg-card p-6 text-card-foreground shadow-sm'>
      <div className='flex flex-wrap items-center justify-between gap-3'>
        <h2 className='text-lg font-semibold'>{title}</h2>
        {action}
      </div>
      <div className='mt-4'>{children}</div>
    </section>
  )
}

function StatCard({
  icon: Icon,
  label,
  value,
  hint,
}: {
  icon: LucideIcon
  label: string
  value: ReactNode
  hint?: string
}) {
  return (
    <div className='rounded-2xl border bg-card p-5 text-card-foreground shadow-sm'>
      <div className='flex items-center justify-between gap-3'>
        <p className='text-xs uppercase tracking-wide text-muted-foreground'>{label}</p>
        <Icon className='h-4 w-4 shrink-0 text-muted-foreground' aria-hidden='true' />
      </div>
      <p className='mt-3 text-2xl font-semibold tracking-tight'>{value}</p>
      {hint ? <p className='mt-1 text-xs text-muted-foreground'>{hint}</p> : null}
    </div>
  )
}

function byNewest<T extends { updated_at: string }>(items: T[], take: number): T[] {
  return [...items]
    .sort((a, b) => (Date.parse(b.updated_at) || 0) - (Date.parse(a.updated_at) || 0))
    .slice(0, take)
}

function byCreatedNewest(items: Workspace[], take: number): Workspace[] {
  return [...items]
    .sort(
      (a, b) =>
        (Date.parse(b.created_at ?? '') || 0) - (Date.parse(a.created_at ?? '') || 0)
    )
    .slice(0, take)
}

export function DashboardPage() {
  const { t, i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh' : 'en'
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const storedUser = useAuthStore((state) => state.user)
  const clear = useAuthStore((state) => state.clear)

  const { data: fetchedUser } = useQuery(selfQueryOptions)
  const user = storedUser ?? fetchedUser ?? null

  const favoritesQuery = useQuery({
    ...favoritesQueryOptions,
    enabled: Boolean(user),
  })
  const workspacesQuery = useQuery({
    queryKey: WORKSPACES_QUERY_KEY,
    queryFn: fetchWorkspaces,
    enabled: Boolean(user),
    staleTime: 30_000,
  })
  const chatQuery = useQuery({
    queryKey: ['chat', 'status'],
    queryFn: fetchChatStatus,
    enabled: Boolean(user),
    staleTime: 60_000,
    retry: 1,
  })
  const modelsQuery = useQuery(modelListQueryOptions)
  const datasetsQuery = useQuery(datasetListQueryOptions)

  if (!user) return null

  const role =
    user.role >= 100 ? t('Administrator') : user.role >= 1 ? t('Member') : t('Guest')

  const favorites = favoritesQuery.data ?? []
  const workspaces = workspacesQuery.data ?? []
  const models = modelsQuery.data?.models ?? []
  const datasets = datasetsQuery.data?.datasets ?? []
  const chatModels = chatQuery.data?.models ?? []
  const chatEnabled = chatQuery.data?.enabled === true

  const catalogTotal = modelsQuery.data?.total ?? models.length
  const datasetTotal = datasetsQuery.data?.total ?? datasets.length
  const runningWorkspaces = workspaces.filter(
    (workspace) => workspace.phase === 'running'
  ).length
  const recentWorkspaces = byCreatedNewest(workspaces, 3)
  const recentModels = byNewest(models, 3)
  const recentDatasets = byNewest(datasets, 3)

  const quickStart: Array<{
    key: string
    label: string
    done: boolean
    to?: QuickTarget
  }> = [
    { key: 'email', label: t('dashboard.start.email'), done: user.email_verified },
    {
      key: 'favorite',
      label: t('dashboard.start.favorite'),
      done: favorites.length > 0,
      to: '/models',
    },
    {
      key: 'workspace',
      label: t('dashboard.start.workspace'),
      done: workspaces.length > 0,
      to: '/studio',
    },
    {
      key: 'chat',
      label: t('dashboard.start.chat'),
      done: chatModels.length > 0,
      to: '/chat',
    },
  ]
  const allDone = quickStart.every((item) => item.done)

  const onSignOut = async () => {
    try {
      await logoutRequest()
    } catch {
      // Logout is idempotent server-side; clear the client state regardless.
    }
    queryClient.setQueryData(['auth', 'self'], null)
    clear()
    toast.success(t('Signed out'))
    navigate({ to: '/', replace: true })
  }

  const favoriteMeta = (favorite: Favorite): string => {
    if (favorite.kind === 'model') {
      return (
        models.find((model) => model.model === favorite.name)?.task ||
        t('dashboard.favorites.model')
      )
    }
    return (
      datasets.find((dataset) => dataset.dataset === favorite.name)?.format ||
      t('dashboard.favorites.dataset')
    )
  }

  return (
    <div className='min-h-svh bg-background'>
      <SiteHeader />
      <main className='mx-auto w-full max-w-6xl px-6 pb-24 pt-14 sm:pt-16'>
        <div className='flex flex-wrap items-start justify-between gap-6'>
          <div>
            <h1 className='text-3xl font-semibold tracking-tight sm:text-4xl'>
              {t('Welcome, {{name}}', { name: user.display_name || user.username })}
            </h1>
            <p className='mt-3 max-w-2xl text-sm text-muted-foreground'>
              {t('dashboard.subtitle')}
            </p>
          </div>
          <div className='flex flex-wrap items-center gap-2'>
            <Link
              to='/upload'
              search={{ kind: 'model', visibility: 'public' }}
              className={buttonVariants({ variant: 'outline', size: 'sm' })}
            >
              <Upload aria-hidden='true' className='h-4 w-4' />
              {t('uploads.actions.upload')}
            </Link>
            <Link to='/chat' className={buttonVariants({ size: 'sm' })}>
              <MessageSquare aria-hidden='true' className='h-4 w-4' />
              {t('dashboard.actions.chat')}
            </Link>
            <Link
              to='/studio'
              className={buttonVariants({ variant: 'outline', size: 'sm' })}
            >
              <Workflow aria-hidden='true' className='h-4 w-4' />
              {t('dashboard.actions.studio')}
            </Link>
            <Link
              to='/models'
              className={buttonVariants({ variant: 'outline', size: 'sm' })}
            >
              <Boxes aria-hidden='true' className='h-4 w-4' />
              {t('dashboard.actions.models')}
            </Link>
            {user.role >= 100 ? (
              <Link
                to='/audit'
                className={buttonVariants({ variant: 'outline', size: 'sm' })}
              >
                <ScrollText aria-hidden='true' className='h-4 w-4' />
                {t('dashboard.actions.audit')}
              </Link>
            ) : null}
            <Button variant='ghost' size='sm' onClick={() => void onSignOut()}>
              <LogOut aria-hidden='true' className='h-4 w-4' />
              {t('Sign out')}
            </Button>
          </div>
        </div>

        <div className='mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
          <StatCard icon={Boxes} label={t('dashboard.stats.models')} value={catalogTotal} />
          <StatCard
            icon={Database}
            label={t('dashboard.stats.datasets')}
            value={datasetTotal}
          />
          <StatCard
            icon={Star}
            label={t('dashboard.stats.favorites')}
            value={favorites.length}
          />
          <StatCard
            icon={Server}
            label={t('dashboard.stats.workbenches')}
            value={workspaces.length}
            hint={
              workspaces.length > 0
                ? t('dashboard.stats.runningOf', {
                    running: runningWorkspaces,
                    total: workspaces.length,
                  })
                : undefined
            }
          />
        </div>

        <div className='mt-6 grid gap-6 lg:grid-cols-[1.35fr_0.9fr]'>
          <div className='space-y-6'>
            <SectionCard title={t('dashboard.start.title')}>
              <ul className='space-y-3'>
                {quickStart.map((item) => (
                  <li
                    key={item.key}
                    className='flex items-center justify-between gap-3'
                  >
                    <div className='flex min-w-0 items-center gap-2'>
                      {item.done ? (
                        <CheckCircle2
                          aria-hidden='true'
                          className='h-4 w-4 shrink-0 text-emerald-600'
                        />
                      ) : (
                        <Circle
                          aria-hidden='true'
                          className='h-4 w-4 shrink-0 text-muted-foreground'
                        />
                      )}
                      <span
                        className={cn(
                          'truncate text-sm',
                          item.done ? 'text-muted-foreground' : 'font-medium'
                        )}
                      >
                        {item.label}
                      </span>
                    </div>
                    {!item.done && item.to ? (
                      <Link
                        to={item.to}
                        className='inline-flex shrink-0 items-center gap-1 text-xs font-medium text-foreground underline-offset-4 hover:underline'
                      >
                        {t('dashboard.start.open')}
                        <ArrowRight aria-hidden='true' className='h-3 w-3' />
                      </Link>
                    ) : null}
                  </li>
                ))}
              </ul>
              {allDone ? (
                <p className='mt-4 text-sm text-muted-foreground'>
                  {t('dashboard.start.done')}
                </p>
              ) : null}
            </SectionCard>

            <SectionCard
              title={t('dashboard.workspaces.title')}
              action={
                <Link
                  to='/studio'
                  className='inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground'
                >
                  {t('dashboard.workspaces.open')}
                  <ArrowRight aria-hidden='true' className='h-3 w-3' />
                </Link>
              }
            >
              {recentWorkspaces.length === 0 ? (
                <p className='text-sm text-muted-foreground'>
                  {t('dashboard.workspaces.empty')}
                </p>
              ) : (
                <ul className='divide-y'>
                  {recentWorkspaces.map((workspace) => (
                    <li
                      key={workspace.id}
                      className='flex items-center justify-between gap-4 py-3 first:pt-0 last:pb-0'
                    >
                      <div className='min-w-0'>
                        <p className='truncate text-sm font-medium'>
                          {workspace.name || workspace.source_name}
                        </p>
                        <p className='mt-0.5 truncate text-xs text-muted-foreground'>
                          {t('dashboard.workspaces.meta', {
                            kind: t(`studio.workspace.kinds.${workspace.kind}`),
                            source: workspace.source_name,
                            time: formatRelativeTime(workspace.created_at, locale),
                          })}
                        </p>
                      </div>
                      <span
                        className={cn(
                          'shrink-0 rounded-full border px-2 py-0.5 text-[11px]',
                          workspace.phase === 'running'
                            ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                            : 'border-border bg-muted text-muted-foreground'
                        )}
                      >
                        {t(`studio.workspace.phases.${workspace.phase}`)}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </SectionCard>

            <SectionCard
              title={t('dashboard.catalog.title')}
              action={
                <Link
                  to='/models'
                  className='inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground'
                >
                  {t('dashboard.catalog.allModels')}
                  <ArrowRight aria-hidden='true' className='h-3 w-3' />
                </Link>
              }
            >
              {recentModels.length === 0 && recentDatasets.length === 0 ? (
                <p className='text-sm text-muted-foreground'>
                  {t('dashboard.catalog.empty')}
                </p>
              ) : (
                <div className='space-y-5'>
                  {recentModels.length > 0 ? (
                    <div>
                      <h3 className='font-mono text-[11px] uppercase tracking-widest text-muted-foreground'>
                        {t('dashboard.catalog.models')}
                      </h3>
                      <ul className='mt-1 divide-y'>
                        {recentModels.map((model) => (
                          <li key={model.model}>
                            <Link
                              to='/models/$name'
                              params={{ name: model.model }}
                              className='flex items-center justify-between gap-3 py-3'
                            >
                              <div className='min-w-0'>
                                <p className='truncate text-sm font-medium'>
                                  {model.display_name || model.model}
                                </p>
                                <p className='mt-0.5 truncate text-xs text-muted-foreground'>
                                  {[
                                    model.publisher,
                                    model.task,
                                    formatRelativeTime(model.updated_at, locale),
                                  ]
                                    .filter(Boolean)
                                    .join(' · ')}
                                </p>
                              </div>
                              <ArrowRight
                                aria-hidden='true'
                                className='h-4 w-4 shrink-0 text-muted-foreground'
                              />
                            </Link>
                          </li>
                        ))}
                      </ul>
                    </div>
                  ) : null}
                  {recentDatasets.length > 0 ? (
                    <div>
                      <div className='flex items-center justify-between gap-3'>
                        <h3 className='font-mono text-[11px] uppercase tracking-widest text-muted-foreground'>
                          {t('dashboard.catalog.datasets')}
                        </h3>
                        <Link
                          to='/datasets'
                          className='text-xs font-medium text-muted-foreground hover:text-foreground'
                        >
                          {t('dashboard.catalog.allDatasets')}
                        </Link>
                      </div>
                      <ul className='mt-1 divide-y'>
                        {recentDatasets.map((dataset) => (
                          <li key={dataset.dataset}>
                            <Link
                              to='/datasets/$name'
                              params={{ name: dataset.dataset }}
                              className='flex items-center justify-between gap-3 py-3'
                            >
                              <div className='min-w-0'>
                                <p className='truncate text-sm font-medium'>
                                  {dataset.display_name || dataset.dataset}
                                </p>
                                <p className='mt-0.5 truncate text-xs text-muted-foreground'>
                                  {[
                                    dataset.format,
                                    dataset.record_count
                                      ? t('dashboard.catalog.records', {
                                          count: dataset.record_count,
                                          value: dataset.record_count.toLocaleString(),
                                        })
                                      : '',
                                    formatRelativeTime(dataset.updated_at, locale),
                                  ]
                                    .filter(Boolean)
                                    .join(' · ')}
                                </p>
                              </div>
                              <ArrowRight
                                aria-hidden='true'
                                className='h-4 w-4 shrink-0 text-muted-foreground'
                              />
                            </Link>
                          </li>
                        ))}
                      </ul>
                    </div>
                  ) : null}
                </div>
              )}
            </SectionCard>
          </div>

          <div className='space-y-6'>
            <SectionCard
              title={t('dashboard.chat.title')}
              action={
                chatEnabled && chatModels.length > 0 ? (
                  <Link to='/chat' className={buttonVariants({ size: 'sm' })}>
                    {t('dashboard.chat.start')}
                  </Link>
                ) : undefined
              }
            >
              {chatQuery.isError || chatQuery.data?.enabled === false ? (
                <p className='text-sm text-muted-foreground'>
                  {t('dashboard.chat.disabled')}
                </p>
              ) : chatModels.length > 0 ? (
                <div>
                  <p className='text-sm text-muted-foreground'>
                    {t('dashboard.chat.available', { count: chatModels.length })}
                  </p>
                  <ul className='mt-3 space-y-2'>
                    {chatModels.slice(0, 3).map((model) => (
                      <li key={model.id} className='flex items-center gap-2 text-sm'>
                        <MessageSquare
                          aria-hidden='true'
                          className='h-4 w-4 shrink-0 text-muted-foreground'
                        />
                        <span className='truncate'>{model.name}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              ) : (
                <div>
                  <p className='text-sm text-muted-foreground'>
                    {t('dashboard.chat.empty')}
                  </p>
                  <Link
                    to='/studio'
                    className={cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'mt-3')}
                  >
                    {t('dashboard.chat.deploy')}
                  </Link>
                </div>
              )}
            </SectionCard>

            <SectionCard
              title={t('dashboard.favorites.title')}
              action={
                <Link
                  to='/models'
                  className='inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground'
                >
                  {t('dashboard.favorites.browse')}
                  <ArrowRight aria-hidden='true' className='h-3 w-3' />
                </Link>
              }
            >
              {favorites.length === 0 ? (
                <p className='text-sm text-muted-foreground'>
                  {t('dashboard.favorites.empty')}
                </p>
              ) : (
                <ul className='divide-y'>
                  {favorites.slice(0, 6).map((favorite) => {
                    const meta = favoriteMeta(favorite)
                    const content = (
                      <>
                        <div className='flex min-w-0 items-center gap-2'>
                          <Star
                            aria-hidden='true'
                            className='h-4 w-4 shrink-0 text-muted-foreground'
                          />
                          <div className='min-w-0'>
                            <p className='truncate text-sm font-medium'>
                              {favorite.name}
                            </p>
                            <p className='mt-0.5 truncate text-xs text-muted-foreground'>
                              {meta}
                            </p>
                          </div>
                        </div>
                        <ArrowRight
                          aria-hidden='true'
                          className='h-4 w-4 shrink-0 text-muted-foreground'
                        />
                      </>
                    )
                    return (
                      <li key={`${favorite.kind}:${favorite.name}`}>
                        {favorite.kind === 'model' ? (
                          <Link
                            to='/models/$name'
                            params={{ name: favorite.name }}
                            className='flex items-center justify-between gap-3 py-3'
                          >
                            {content}
                          </Link>
                        ) : (
                          <Link
                            to='/datasets/$name'
                            params={{ name: favorite.name }}
                            className='flex items-center justify-between gap-3 py-3'
                          >
                            {content}
                          </Link>
                        )}
                      </li>
                    )
                  })}
                </ul>
              )}
            </SectionCard>

            <SectionCard title={t('Your account')}>
              <dl className='grid gap-4 sm:grid-cols-2'>
                <div>
                  <dt className='text-xs uppercase tracking-wide text-muted-foreground'>
                    {t('Username')}
                  </dt>
                  <dd className='mt-1 truncate text-sm font-medium'>{user.username}</dd>
                </div>
                <div className='sm:col-span-2'>
                  <dt className='text-xs uppercase tracking-wide text-muted-foreground'>
                    {t('Email')}
                  </dt>
                  <dd className='mt-1 flex min-w-0 flex-col items-start gap-1 text-sm font-medium'>
                    <span className='max-w-full break-all'>{user.email || '—'}</span>
                    {user.email ? (
                      <span className='shrink-0 rounded-full border border-border px-2 py-0.5 text-[11px] font-normal text-muted-foreground'>
                        {user.email_verified ? t('Email verified') : t('Not verified')}
                      </span>
                    ) : null}
                  </dd>
                </div>
                <div>
                  <dt className='text-xs uppercase tracking-wide text-muted-foreground'>
                    {t('Role')}
                  </dt>
                  <dd className='mt-1 text-sm font-medium'>{role}</dd>
                </div>
                <div>
                  <dt className='text-xs uppercase tracking-wide text-muted-foreground'>
                    {t('Joined')}
                  </dt>
                  <dd className='mt-1 text-sm font-medium'>
                    {formatDate(user.created_at, locale)}
                  </dd>
                </div>
                <div>
                  <dt className='text-xs uppercase tracking-wide text-muted-foreground'>
                    {t('dashboard.account.lastSignIn')}
                  </dt>
                  <dd className='mt-1 text-sm font-medium'>
                    {user.last_login_at
                      ? formatRelativeTime(user.last_login_at, locale)
                      : '—'}
                  </dd>
                </div>
              </dl>
            </SectionCard>
          </div>
        </div>
      </main>
    </div>
  )
}
